package support

import (
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// One bounded SQL projection per page. Never fetch a whole thread, query a
// language model, read a policy or call an order API in the queue background.
type queueHint struct {
	Topic   string   `json:"topic,omitempty"`
	Pending []string `json:"pending"`
	Review  bool     `json:"review"`
	Pins    int      `json:"pins"`
	Version int64    `json:"version"`
	Inbound bool     `json:"inbound"`
}

func hintFromAnchors(rows []caseAnchor, incoming int64) queueHint {
	topic, seq := currentTopic(rows)
	hint := queueHint{Topic: topic, Pending: []string{}, Inbound: incoming != 0}
	for _, r := range rows {
		hint.Version = max(hint.Version, r.Seq)
		if r.State == "clear" {
			continue
		}
		if strings.HasPrefix(r.Slot, "source:") && r.State == "pinned" && r.Seq > seq {
			hint.Pins++
		}
		if !slices.Contains(taskSlots, r.Slot) {
			continue
		}
		if r.State == "pending" || r.Seq < seq || incoming != 0 && r.IncomingID != incoming {
			hint.Pending = append(hint.Pending, r.Slot)
			if r.State == "done" {
				hint.Review = true
			}
		}
	}
	return hint
}
func (s *session) enrichQueue(db *gorm.DB, chats []Chat) {
	if len(chats) == 0 || len(chats) > 300 {
		return
	}
	keys := make([]string, len(chats))
	for i, c := range chats {
		keys[i] = s.caseScope(c.ID)
	}
	// The group key must include scope: many cases have the same seq.
	latest := db.Model(&caseAnchor{}).Select("scope,slot,MAX(seq) AS seq").Where("scope IN ?", keys).Group("scope,slot")
	var items []caseAnchor
	if db.Table("support_case_anchors AS a").
		Select("a.scope,a.seq,a.slot,a.state,a.incoming_id").
		Joins("INNER JOIN (?) AS newest ON newest.scope=a.scope AND newest.seq=a.seq AND newest.slot=a.slot", latest).
		Order("a.seq DESC").Scan(&items).Error != nil {
		return
	}
	grouped := make(map[string][]caseAnchor, len(keys))
	for _, row := range items {
		grouped[row.Scope] = append(grouped[row.Scope], row)
	}
	for i, key := range keys {
		hint := hintFromAnchors(grouped[key], chats[i].LastIncoming)
		chats[i].Triage = &hint
	}
}

// Recipes add checks, not conclusions. They do not mutate the channel or
// replace hand-picked evidence. Checked or explicitly cleared slots stay put.
type recipe struct {
	topic string
	tasks []string
}

var recipes = map[string]recipe{
	"exchange": {"exchange", []string{"delivery", "packaging", "return_fee", "replacement"}},
	"return":   {"return", []string{"delivery", "packaging", "return_fee"}},
	"shipping": {"shipping", []string{"delivery", "follow_up"}},
	"product":  {"product", []string{"product_specs", "follow_up"}},
	"invoice":  {"invoice", []string{"invoice_details", "follow_up"}},
}

type playbookRequest struct {
	Revision string `json:"revision"`
	Version  *int64 `json:"version"`
	Recipe   string `json:"recipe"`
	Apply    bool   `json:"apply"`
}
type playbookResult struct {
	Recipe    string    `json:"recipe"`
	Add       []string  `json:"add"`
	Keep      []string  `json:"keep"`
	Skipped   []string  `json:"skipped"`
	AddsTopic bool      `json:"adds_topic"`
	Conflict  bool      `json:"conflict"`
	Applied   bool      `json:"applied"`
	Hint      queueHint `json:"hint"`
}

func previewPlan(rows []caseAnchor, incoming int64, key string) playbookResult {
	r := recipes[key]
	h := hintFromAnchors(rows, incoming)
	plan := playbookResult{Recipe: key, Hint: h, Add: []string{}, Keep: []string{}, Skipped: []string{}, AddsTopic: h.Topic == "", Conflict: h.Topic != "" && h.Topic != r.topic}
	// Recording a new topic invalidates older pins and completed tasks.
	// Do not do that implicitly when a case already has manual evidence.
	if h.Pins > 0 || slices.ContainsFunc(rows, func(a caseAnchor) bool { return a.State == "done" }) {
		plan.AddsTopic = false
	}
	for _, task := range r.tasks {
		i := slices.IndexFunc(rows, func(a caseAnchor) bool { return a.Slot == task })
		switch {
		case i < 0:
			plan.Add = append(plan.Add, task)
		case rows[i].State == "clear":
			plan.Skipped = append(plan.Skipped, task)
		default:
			plan.Keep = append(plan.Keep, task)
		}
	}
	return plan
}
func (a *API) playbook(c *gin.Context, s *session, id int64) error {
	if a.db == nil {
		return dbProblem
	}
	if c.Request.URL.RawQuery != "" {
		return invalid
	}
	var req playbookRequest
	if !parse(c, &req) {
		return nil
	}
	r, ok := recipes[req.Recipe]
	if !ok || req.Version == nil || *req.Version < 0 || len(req.Revision) != 64 {
		return invalid
	}
	ctx := c.Request.Context()
	page, err := s.history(ctx, id, 0, 0)
	if err != nil {
		return err
	}
	if !page.Chat.CanDraft && !page.Chat.CanReply {
		return forbidden
	}
	if page.Chat.Revision != req.Revision {
		return changed
	}
	db := a.db.WithContext(ctx)
	rows, version, err := s.anchors(db, id)
	if err != nil {
		return err
	}
	if version != *req.Version {
		return memoryConflict
	}
	incoming := latestInbound(page)
	plan := previewPlan(rows, incoming, req.Recipe)
	if !req.Apply {
		if err := a.localAccess(ctx, s); err != nil {
			return err
		}
		respond(c, plan)
		return nil
	}
	if plan.Conflict {
		return fail(409, "PLAYBOOK_TOPIC_CONFLICT")
	}
	if len(plan.Add) == 0 && !plan.AddsTopic {
		return fail(409, "PLAYBOOK_COMPLETE")
	}
	if lock, err := s.locked(db, id); err != nil {
		return err
	} else if lock != nil {
		return busy
	}
	if err = a.recheck(ctx, s, page.Chat); err != nil {
		return err
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		// Inserting the first slot claims the expected version. All changes
		// roll back if another tab wins or any subsequent insert fails.
		appendSlot := func(slot, state string) error {
			if err := s.appendAnchor(tx, page, version, caseAnchor{Slot: slot, State: state}); err != nil {
				return err
			}
			version++
			return nil
		}
		if plan.AddsTopic {
			if err := appendSlot("topic", r.topic); err != nil {
				return err
			}
		}
		for _, task := range plan.Add {
			if err := appendSlot(task, "pending"); err != nil {
				return err
			}
		}
		fresh, _, err := s.anchors(tx, id)
		if err != nil {
			return err
		}
		plan.Hint = hintFromAnchors(fresh, incoming)
		return nil
	})
	if err != nil {
		return err
	}
	plan.Applied = true
	respond(c, plan)
	return nil
}
