package support

import (
	"context"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// A case is not a user session. Grants can change between shifts, but two
// inboxes (or two sellers reusing an inbox) must never share the same case.
func (s *session) caseScope(id int64) string {
	g := s.grant
	var seller, market, mailbox, mode string
	if a := g.Amazon; a != nil {
		seller, market, mailbox, mode = a.SellerID, a.MarketplaceID, a.Mailbox, a.Mode
	}
	return fingerprint("case-v1", g.TenantID, g.ID, s.scope(id), seller, market, mailbox, mode)
}

// No free text: even the agent cannot put a raw email or an order reference
// into the handoff log. Source material is always read from its owner.
type caseAnchor struct {
	Scope          string `gorm:"primaryKey"`
	Seq            int64  `gorm:"primaryKey;autoIncrement:false"`
	TenantID       uint64
	BindingID      string
	ConversationID int64
	ActorID        string
	Slot           string
	State          string
	ChunkID        string
	Digest         string
	IncomingID     int64
	CreatedAt      time.Time
}

func (caseAnchor) TableName() string { return "support_case_anchors" }

var memoryConflict = fail(409, "MEMORY_CHANGED")
var taskSlots = []string{"delivery", "packaging", "return_fee", "replacement", "follow_up", "product_specs", "invoice_details"}

const sourceSlots = 4

type memoryCommand struct {
	Revision      string `json:"revision"`
	Version       *int64 `json:"version"`
	Action        string `json:"action"`
	Key           string `json:"key"`
	SourceVersion string `json:"source_version,omitempty"`
}

type memoryItem struct {
	Key           string    `json:"key"`
	State         string    `json:"state"`
	Mine          bool      `json:"mine"`
	At            time.Time `json:"at"`
	ChunkID       string    `json:"chunk_id,omitempty"`
	Title         string    `json:"title,omitempty"`
	SourceVersion string    `json:"source_version,omitempty"`
	Suffix        string    `json:"suffix,omitempty"`
}

type memoryEvent struct {
	Kind  string    `json:"kind"`
	State string    `json:"state"`
	At    time.Time `json:"at"`
}

type handoff struct {
	Topic      string        `json:"topic,omitempty"`
	Revision   string        `json:"revision"`
	Version    int64         `json:"version"`
	Writable   bool          `json:"writable"`
	IncomingID int64         `json:"incoming_id"`
	LastSide   string        `json:"last_side,omitempty"`
	LastStatus string        `json:"last_status,omitempty"`
	LastAt     int64         `json:"last_at,omitempty"`
	Tasks      []memoryItem  `json:"tasks"`
	Evidence   []memoryItem  `json:"evidence"`
	Order      *memoryItem   `json:"order,omitempty"`
	Operations []memoryEvent `json:"operations"`
}

func articleDigest(ref *Article) string {
	return fingerprint(ref.KBID, ref.DocumentID, ref.ChunkID, ref.Index, ref.Page, ref.Title, ref.Content)
}

// Never trust the stale snippet from a browser, or a previous grant. If even
// the title cannot be re-authorized, only the opaque slot number survives.
func (a *API) liveSource(ctx context.Context, g Grant, id string) *Article {
	if a.knowledge == nil || len(g.KnowledgeBases) == 0 || !slug.MatchString(id) {
		return nil
	}
	ref, err := a.knowledge.Source(ctx, g, id)
	if err != nil || ref == nil || ref.ChunkID != id || ref.DocumentID == "" ||
		!slices.Contains(g.KnowledgeBases, ref.KBID) || strings.TrimSpace(ref.Content) == "" {
		return nil
	}
	return ref
}

func (a *API) localAccess(ctx context.Context, s *session) error {
	actor, ok := a.authenticate(ctx)
	if !ok || actor != s.grant.Actor {
		return denied
	}
	cfg, err := loadConfig(a.path)
	if err != nil {
		return denied
	}
	for _, g := range a.allowedSeats(ctx, cfg.grants(actor), s.grant.ID) {
		if g.ID != s.grant.ID || !reflect.DeepEqual(g, s.grant) {
			continue
		}
		token, err := g.secret(a.path)
		if err != nil || token != s.token {
			return denied
		}
		return nil
	}
	return denied
}

func (a *API) recheck(ctx context.Context, s *session, chat Chat) error {
	if err := a.localAccess(ctx, s); err != nil {
		return err
	}
	if err := s.verify(ctx, true); err != nil {
		return err
	}
	after, err := s.detail(ctx, chat.ID)
	if err != nil {
		return err
	}
	if after.Revision != chat.Revision {
		return changed
	}
	return nil
}

// Changing the case topic never silently transfers an earlier policy decision.
// Keep the references for review; only newly checked ones enter recall.
func currentTopic(rows []caseAnchor) (string, int64) {
	for _, row := range rows {
		if row.Slot == "topic" {
			return row.State, row.Seq
		}
	}
	return "", 0
}
func needsCheck(r caseAnchor, incoming, topicSeq int64) bool {
	return r.State != "done" || incoming == 0 || r.IncomingID != incoming || r.Seq < topicSeq
}

func latestInbound(page chatPage) int64 {
	var last int64
	for _, m := range page.Messages {
		if m.Side == "in" && m.ID > last {
			last = m.ID
		}
	}
	return last
}

func (s *session) anchors(db *gorm.DB, id int64) ([]caseAnchor, int64, error) {
	scope := s.caseScope(id)
	// At most one topic, seven tasks, four sources and a single order marker. Select the
	// last row of *each* slot so a busy thread cannot evict an unfinished task.
	latest := db.Model(&caseAnchor{}).Select("MAX(seq)").Where("scope = ?", scope).Group("slot")
	var rows []caseAnchor
	err := db.Where("scope = ? AND seq IN (?)", scope, latest).Order("seq DESC").Find(&rows).Error
	if err != nil {
		return nil, 0, dbProblem
	}
	if len(rows) == 0 {
		return rows, 0, nil
	}
	return rows, rows[0].Seq, nil
}

func (s *session) appendAnchor(db *gorm.DB, page chatPage, version int64, entry caseAnchor) error {
	g := s.grant
	entry.Scope, entry.Seq = s.caseScope(page.Chat.ID), version+1
	entry.TenantID, entry.BindingID, entry.ConversationID = g.TenantID, g.ID, page.Chat.ID
	entry.ActorID, entry.IncomingID = g.UserID, latestInbound(page)
	entry.CreatedAt = time.Now().UTC()
	inserted := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&entry)
	if inserted.Error != nil {
		return dbProblem
	}
	if inserted.RowsAffected != 1 {
		return memoryConflict
	}
	return nil
}

func (a *API) caseMemory(c *gin.Context, s *session, id int64) error {
	if a.db == nil {
		return dbProblem
	}
	if c.Request.URL.RawQuery != "" {
		return invalid
	}
	ctx := c.Request.Context()
	page, err := s.history(ctx, id, 0, 0)
	if err != nil {
		return err
	}
	return a.renderHandoff(c, s, page, true)
}

func (a *API) renderHandoff(c *gin.Context, s *session, page chatPage, checkRemote bool) error {
	ctx, id := c.Request.Context(), page.Chat.ID
	db := a.db.WithContext(ctx)
	rows, version, err := s.anchors(db, id)
	if err != nil {
		return err
	}
	topic, topicSeq := currentTopic(rows)
	result := handoff{
		Topic:    topic,
		Revision: page.Chat.Revision, Version: version, Writable: page.Chat.CanReply || page.Chat.CanDraft,
		IncomingID: latestInbound(page), Tasks: []memoryItem{}, Evidence: []memoryItem{}, Operations: []memoryEvent{},
	}
	var last int64
	for _, m := range page.Messages {
		if m.ID > last {
			last = m.ID
			result.LastSide, result.LastStatus, result.LastAt = m.Side, m.Status, m.CreatedAt
		}
	}
	for _, row := range rows {
		if row.State == "clear" {
			continue
		}
		item := memoryItem{Key: row.Slot, State: row.State, At: row.CreatedAt, Mine: row.ActorID == s.grant.UserID}
		switch {
		case slices.Contains(taskSlots, row.Slot):
			if row.State == "done" && needsCheck(row, result.IncomingID, topicSeq) {
				item.State = "review"
			}
			result.Tasks = append(result.Tasks, item)
		case strings.HasPrefix(row.Slot, "source:"):
			item.State = "unavailable"
			if ref := a.liveSource(ctx, s.grant, row.ChunkID); ref != nil {
				if row.Seq < topicSeq {
					item.State = "review"
				} else if articleDigest(ref) == row.Digest {
					item.State = "current"
					item.ChunkID, item.Title, item.SourceVersion = ref.ChunkID, clip(ref.Title, 100), row.Digest
				} else {
					item.State = "changed"
				}
			}
			result.Evidence = append(result.Evidence, item)
		case row.Slot == "order" && s.grant.AmazonReview:
			// This represents a past check, never the live fulfillment status.
			// A new message, different order or age > 30 min requires rechecking.
			item.State = "review"
			if row.IncomingID == result.IncomingID && page.candidate.State() == "unique" &&
				row.Digest == page.candidate.Reference(row.Scope) && time.Since(row.CreatedAt) < 30*time.Minute {
				item.State = "checked"
				item.Suffix = page.candidate.Suffix()
			}
			result.Order = &item
		}
	}
	var recent []operation
	if db.Select("kind,state,created_at").Where("case_scope = ?", s.caseScope(id)).
		Order("created_at DESC").Limit(5).Find(&recent).Error != nil {
		return dbProblem
	}
	for _, op := range recent {
		result.Operations = append(result.Operations, memoryEvent{Kind: op.Kind, State: op.State, At: op.CreatedAt})
	}
	if checkRemote {
		if err = a.recheck(ctx, s, page.Chat); err != nil {
			return err
		}
	} else if err = a.localAccess(ctx, s); err != nil {
		return err
	}
	respond(c, result)
	return nil
}

func (a *API) change(ctx context.Context, s *session, rows []caseAnchor, cmd memoryCommand) (caseAnchor, error) {
	var empty caseAnchor
	active := make(map[string]caseAnchor)
	for _, row := range rows {
		if row.State != "clear" {
			active[row.Slot] = row
		}
	}
	if cmd.Action != "pin" && cmd.SourceVersion != "" {
		return empty, invalid
	}
	switch cmd.Action {
	case "topic":
		if _, ok := topicTerms[cmd.Key]; !ok || active["topic"].State == cmd.Key {
			return empty, invalid
		}
		return caseAnchor{Slot: "topic", State: cmd.Key}, nil
	case "pending", "done", "clear":
		if !slices.Contains(taskSlots, cmd.Key) {
			return empty, invalid
		}
		if _, ok := active[cmd.Key]; !ok && cmd.Action != "pending" {
			return empty, invalid
		}
		return caseAnchor{Slot: cmd.Key, State: cmd.Action}, nil
	case "unpin":
		if !strings.HasPrefix(cmd.Key, "source:") || active[cmd.Key].ChunkID == "" {
			return empty, invalid
		}
		return caseAnchor{Slot: cmd.Key, State: "clear"}, nil
	case "pin":
		if !slug.MatchString(cmd.Key) || len(cmd.SourceVersion) != 64 {
			return empty, invalid
		}
		ref := a.liveSource(ctx, s.grant, cmd.Key)
		if ref == nil {
			return empty, denied
		}
		digest := articleDigest(ref)
		if digest != cmd.SourceVersion {
			return empty, fail(409, "SOURCE_CHANGED")
		}
		slot := ""
		for i := 1; i <= sourceSlots; i++ {
			key := "source:" + strconv.Itoa(i)
			row, used := active[key]
			if used && row.ChunkID == cmd.Key {
				slot = key
				break
			}
			if !used && slot == "" {
				slot = key
			}
		}
		if slot == "" {
			return empty, fail(409, "MEMORY_FULL")
		}
		return caseAnchor{Slot: slot, State: "pinned", ChunkID: cmd.Key, Digest: digest}, nil
	}
	return empty, invalid
}

// Optimistic concurrency covers both the upstream chat revision and the
// case journal. No HTTP call is made while holding a database transaction.
func (a *API) updateMemory(c *gin.Context, s *session, id int64) error {
	if a.db == nil {
		return dbProblem
	}
	if c.Request.URL.RawQuery != "" {
		return invalid
	}
	var cmd memoryCommand
	if !parse(c, &cmd) {
		return nil
	}
	if len(cmd.Revision) != 64 || cmd.Version == nil || *cmd.Version < 0 {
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
	if cmd.Revision != page.Chat.Revision {
		return changed
	}
	db := a.db.WithContext(ctx)
	rows, version, err := s.anchors(db, id)
	if err != nil {
		return err
	}
	if *cmd.Version != version {
		return memoryConflict
	}
	entry, err := a.change(ctx, s, rows, cmd)
	if err != nil {
		return err
	}
	if err = a.recheck(ctx, s, page.Chat); err != nil {
		return err
	}
	if err = s.appendAnchor(db, page, version, entry); err != nil {
		return err
	}
	// The writer was just reverified. Reuse this page and return the new
	// graph; avoid two additional round trips on every checkbox click.
	return a.renderHandoff(c, s, page, false)
}

// Persist only a successful check. Reopening the graph never calls SP-API.
// Conflicts with manual edits re-read the journal; no task is overwritten.
func (s *session) recordCheck(db *gorm.DB, page chatPage) error {
	scope := s.caseScope(page.Chat.ID)
	marker := caseAnchor{Slot: "order", State: "checked", Digest: page.candidate.Reference(scope)}
	for i := 0; i < 3; i++ {
		_, version, err := s.anchors(db, page.Chat.ID)
		if err != nil {
			return err
		}
		if err = s.appendAnchor(db, page, version, marker); err != memoryConflict {
			return err
		}
	}
	return memoryConflict
}

type caseHint struct {
	Topic    string `json:"topic,omitempty"`
	Pending  int    `json:"pending"`
	Sources  int    `json:"sources"`
	HasCheck bool   `json:"has_check"`
}

func hintFor(rows []caseAnchor, page chatPage, review bool) *caseHint {
	topic, topicSeq := currentTopic(rows)
	hint := caseHint{Topic: topic}
	incoming := latestInbound(page)
	for _, r := range rows {
		if r.State == "clear" {
			continue
		}
		switch {
		case slices.Contains(taskSlots, r.Slot):
			if needsCheck(r, incoming, topicSeq) {
				hint.Pending++
			}
		case r.State == "pinned":
			hint.Sources++
		case r.Slot == "order" && review:
			hint.HasCheck = true
		}
	}
	if hint == (caseHint{}) {
		return nil
	}
	return &hint
}
