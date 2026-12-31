package support

import (
	"errors"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// This reverse edge is policy-centric, never customer-centric. It cannot be
// queried by arbitrary chunk ID, account, buyer name or order suffix.
type policyLink struct {
	ConversationID int64     `json:"conversation_id"`
	State          string    `json:"state"`
	Status         string    `json:"status"`
	At             time.Time `json:"at"`
}

func (s *session) activePolicyReferences(db *gorm.DB, id int64, chunk string) ([]caseAnchor, error) {
	var rows []caseAnchor
	// A clear, replacement in the same slot or newer topic supersedes this
	// edge. Look only at the latest eight candidates, not the entire inbox.
	newer := db.Table("support_case_anchors AS n").Select("1").
		Where("n.scope = a.scope AND n.seq > a.seq AND (n.slot = a.slot OR n.slot = ?)", "topic")
	err := db.Table("support_case_anchors AS a").Select("a.scope, a.seq, a.conversation_id, a.digest, a.created_at").
		Where("a.tenant_id = ? AND a.binding_id = ? AND a.chunk_id = ? AND a.conversation_id <> ?", s.grant.TenantID, s.grant.ID, chunk, id).
		Where("a.state = ? AND NOT EXISTS (?)", "pinned", newer).
		Order("a.created_at DESC, a.seq DESC, a.conversation_id ASC").Limit(8).Find(&rows).Error
	if err != nil {
		return nil, dbProblem
	}
	return rows, nil
}

func (a *API) policyCases(c *gin.Context, s *session, id int64) error {
	if a.db == nil {
		return dbProblem
	}
	if c.Request.URL.RawQuery != "" {
		return invalid
	}
	if !s.grant.Reply && !s.grant.AmazonReview {
		return forbidden
	}
	var req struct {
		Revision string `json:"revision"`
		Version  *int64 `json:"version"`
		Slot     string `json:"slot"`
	}
	if !parse(c, &req) {
		return nil
	}
	if len(req.Revision) != 64 || req.Version == nil || *req.Version < 1 || !strings.HasPrefix(req.Slot, "source:") {
		return invalid
	}
	ctx := c.Request.Context()
	chat, err := s.detail(ctx, id)
	if err != nil {
		return err
	}
	if chat.Revision != req.Revision {
		return changed
	}
	if !chat.Mine || chat.Status != "open" && chat.Status != "resolved" {
		return forbidden
	}
	db := a.db.WithContext(ctx)
	anchors, version, err := s.anchors(db, id)
	if err != nil {
		return err
	}
	if version != *req.Version {
		return memoryConflict
	}
	_, topicSeq := currentTopic(anchors)
	var chunk string
	for _, row := range anchors {
		if row.Slot == req.Slot && row.State == "pinned" && row.Seq > topicSeq {
			chunk = row.ChunkID
			break
		}
	}
	if chunk == "" || a.liveSource(ctx, s.grant, chunk) == nil {
		return denied
	}
	candidates, err := s.activePolicyReferences(db, id, chunk)
	if err != nil {
		return err
	}
	type allowed struct {
		seq    int64
		status string
	}
	visible := make(map[int64]allowed)
	for _, row := range candidates {
		if row.ConversationID <= 0 || row.Scope != s.caseScope(row.ConversationID) {
			continue
		}
		other, err := s.detail(ctx, row.ConversationID)
		if errors.Is(err, denied) {
			continue
		}
		if err != nil {
			return err
		}
		if other.Mine && (other.Status == "open" || other.Status == "resolved") {
			visible[other.ID] = allowed{row.Seq, other.Status}
		}
	}
	if err = a.recheck(ctx, s, chat); err != nil {
		return err
	}
	source := a.liveSource(ctx, s.grant, chunk)
	if source == nil {
		return denied
	}
	digest := articleDigest(source)
	// A concurrent unpin or transfer must not resurrect an old link.
	candidates, err = s.activePolicyReferences(db, id, chunk)
	if err != nil {
		return err
	}
	if _, after, err := s.anchors(db, id); err != nil {
		return err
	} else if after != version {
		return memoryConflict
	}
	result := []policyLink{}
	for _, row := range candidates {
		candidate, ok := visible[row.ConversationID]
		if !ok || row.Seq != candidate.seq || row.Scope != s.caseScope(row.ConversationID) {
			continue
		}
		state := "current"
		if row.Digest != digest {
			state = "changed"
		}
		result = append(result, policyLink{ConversationID: row.ConversationID, State: state, Status: candidate.status, At: row.CreatedAt})
		delete(visible, row.ConversationID)
	}
	// No channel text, identities, raw version hashes or counts of hidden cases.
	respond(c, result)
	return nil
}
