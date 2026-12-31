package support

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	opPending  = "submitting"
	opSuccess  = "accepted"
	opRejected = "rejected"
	opUnknown  = "unknown"
)

// Receipt is deliberately smaller than the persisted request. Never store
// message content, contact profiles, access tokens or raw Chatwoot responses.
type Receipt struct {
	RequestID string    `json:"request_id" gorm:"primaryKey"`
	Kind      string    `json:"kind"`
	State     string    `json:"state"`
	MessageID int64     `json:"message_id,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
type operation struct {
	Receipt        `gorm:"embedded"`
	UserID         string
	TenantID       uint64
	BindingID      string
	ConversationID int64
	AgentID        int64
	Scope          string
	CaseScope      string
	BodyMAC        string
	IntentMAC      string
	Revision       string
	LockSlot       *string
	RevisionSlot   *string
	ReviewedBy     string
}

func (operation) TableName() string { return "support_operations" }

type command struct {
	Revision string `json:"revision"`
	Text     string `json:"text"`
	Status   string `json:"status"`
}

func fingerprint(parts ...any) string {
	b, _ := json.Marshal(parts)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func (s *session) mac(parts ...any) string {
	hash := hmac.New(sha256.New, []byte(s.token))
	b, _ := json.Marshal(parts)
	hash.Write(b)
	return hex.EncodeToString(hash.Sum(nil))
}
func (s *session) scope(id int64) string {
	g := s.grant
	return fingerprint(g.BaseURL, g.AccountID, g.InboxID, id)
}

var (
	dbProblem = fail(503, "LEDGER_UNAVAILABLE")
	busy      = fail(409, "ACTION_PENDING")
	mismatch  = fail(409, "IDEMPOTENCY_CONFLICT")
)

func (s *session) owned(db *gorm.DB, id int64) *gorm.DB {
	g := s.grant
	return db.Where("scope = ? AND user_id = ? AND tenant_id = ? AND binding_id = ? AND agent_id = ?", s.scope(id), g.UserID, g.TenantID, g.ID, g.AgentID)
}
func (s *session) lookup(db *gorm.DB, id int64, key string) (*operation, error) {
	var op operation
	q := s.owned(db, id).Where("request_id = ?", key).Limit(1).Find(&op)
	if q.Error != nil {
		return nil, dbProblem
	}
	if q.RowsAffected == 0 {
		return nil, nil
	}
	if op.State == opPending && time.Since(op.UpdatedAt) > 60*time.Second {
		if err := finish(db, &op, opUnknown, 0, ""); err != nil {
			return nil, err
		}
	}
	return &op, nil
}
func (s *session) locked(db *gorm.DB, id int64) (*Receipt, error) {
	var op operation
	q := db.Where("lock_slot = ?", s.scope(id)).Limit(1).Find(&op)
	if q.Error != nil {
		return nil, dbProblem
	}
	if q.RowsAffected == 0 {
		return nil, nil
	}
	mine, err := s.lookup(db, id, op.RequestID)
	if err != nil {
		return nil, err
	}
	if mine == nil {
		return &Receipt{State: "blocked"}, nil
	}
	return &mine.Receipt, nil
}
func finish(db *gorm.DB, op *operation, state string, message int64, reviewer string) error {
	now := time.Now().UTC()
	updates := map[string]any{"state": state, "message_id": message, "updated_at": now, "reviewed_by": reviewer}
	if state == opRejected || state == opSuccess {
		updates["lock_slot"] = nil
	}
	// A resolved conversation may reopen and legitimately reach an earlier
	// state again. Keep a permanent version reservation only for a reply;
	// management requests still have the in-flight lock and preflight check.
	if state == opRejected || state == opSuccess && op.Kind != "reply" {
		updates["revision_slot"] = nil
	}
	q := db.Model(&operation{}).Where("request_id = ? AND state = ?", op.RequestID, op.State).Updates(updates)
	if q.Error != nil || q.RowsAffected != 1 {
		return dbProblem
	}
	op.State = state
	op.MessageID = message
	op.UpdatedAt = now
	return nil
}

// Execute holds a unique database reservation, not a transaction, while
// calling Chatwoot. Unknown outcomes retain their lock across process restarts.
func (s *session) execute(ctx context.Context, db *gorm.DB, id int64, key, kind string, cmd command) (Receipt, error) {
	g := s.grant
	cmd.Text = strings.TrimSpace(cmd.Text)
	if len(cmd.Revision) != 64 || len(key) != 36 {
		return Receipt{}, invalid
	}
	switch kind {
	case "reply":
		if !g.Reply || g.Amazon != nil {
			return Receipt{}, forbidden
		}
		if cmd.Text == "" || utf8.RuneCountInString(cmd.Text) > 2000 || cmd.Status != "" {
			return Receipt{}, invalid
		}
	case "claim", "status":
		if !g.Manage {
			return Receipt{}, forbidden
		}
		if cmd.Text != "" || kind == "claim" && cmd.Status != "" || kind == "status" && cmd.Status != "open" && cmd.Status != "resolved" {
			return Receipt{}, invalid
		}
	default:
		return Receipt{}, invalid
	}
	scope := s.scope(id)
	rev := fingerprint(scope, cmd.Revision)
	digest := s.mac("intent", scope, g.UserID, kind, cmd)
	existing := func() (Receipt, error) {
		saved, err := s.lookup(db, id, key)
		if err != nil {
			return Receipt{}, err
		}
		if saved == nil || saved.IntentMAC != digest {
			return Receipt{}, mismatch
		}
		return saved.Receipt, nil
	}
	var count int64
	if db.Model(&operation{}).Where("request_id = ?", key).Count(&count).Error != nil {
		return Receipt{}, dbProblem
	}
	if count > 0 {
		if _, e := s.detail(ctx, id); e != nil {
			return Receipt{}, e
		}
		return existing()
	}
	current, err := s.detail(ctx, id)
	if err != nil {
		return Receipt{}, err
	}
	if current.Revision != cmd.Revision {
		return Receipt{}, changed
	}
	if kind == "reply" && !current.CanReply || kind == "claim" && !current.CanClaim || kind == "status" && (!current.CanChangeStatus || current.Status == cmd.Status) {
		return Receipt{}, forbidden
	}
	op := operation{Receipt: Receipt{RequestID: key, Kind: kind, State: opPending}, TenantID: g.TenantID, UserID: g.UserID, BindingID: g.ID, AgentID: g.AgentID, ConversationID: id, Scope: scope, CaseScope: s.caseScope(id), Revision: cmd.Revision, LockSlot: &scope, RevisionSlot: &rev, IntentMAC: digest, BodyMAC: s.mac("reply", cmd.Text)}
	insert := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&op)
	if insert.Error != nil {
		return Receipt{}, dbProblem
	}
	if insert.RowsAffected == 0 {
		if prior, err := existing(); err == nil {
			return prior, nil
		}
		if locked, err := s.locked(db, id); err != nil {
			return Receipt{}, err
		} else if locked != nil {
			return Receipt{}, busy
		}
		return Receipt{}, changed
	}
	// Guard against an update that arrived while reserving the operation.
	refreshed, err := s.detail(ctx, id)
	if err != nil || refreshed.Revision != cmd.Revision {
		if e := finish(db, &op, opRejected, 0, ""); e != nil {
			return Receipt{}, e
		}
		if err != nil {
			return Receipt{}, err
		}
		return Receipt{}, changed
	}
	state, messageID := opUnknown, int64(0)
	switch kind {
	case "reply":
		var response upstreamMessage
		err = s.call(ctx, s.convURL(id)+"/messages", map[string]any{"content": cmd.Text, "content_type": "text", "message_type": "outgoing", "private": false}, &response)
		if err == nil {
			if m, ok := response.public(g, id); ok && m.Side == "out" && response.Sender.ID == g.AgentID {
				state = opSuccess
				messageID = m.ID
			}
		}
	case "claim", "status":
		endpoint := s.convURL(id) + "/toggle_status"
		payload := map[string]any{"status": cmd.Status}
		if kind == "claim" {
			endpoint = s.convURL(id) + "/assignments"
			payload = map[string]any{"assignee_id": g.AgentID}
		}
		err = s.call(ctx, endpoint, payload, nil)
		if err == nil {
			// A successful HTTP status is not proof of who now owns the conversation.
			if after, e := s.detail(ctx, id); e == nil && (kind == "claim" && after.Mine || kind == "status" && after.Status == cmd.Status) {
				state = opSuccess
			}
		}
	}
	if definitive(err) {
		state = opRejected
	}
	// A client may have aborted while Chatwoot was accepting this request.
	settle, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if e := finish(db.WithContext(settle), &op, state, messageID, ""); e != nil {
		op.State = opUnknown
	}
	if state == opRejected && err != nil {
		return Receipt{}, err
	}
	return op.Receipt, nil
}

// Only an authorised operator of the same binding can resolve an unknown
// request. A confirmed reply must have a matching public upstream message.
func (s *session) reconcile(ctx context.Context, db *gorm.DB, id int64, key string, submitted bool, messageID int64) (Receipt, error) {
	op, err := s.lookup(db, id, key)
	if err != nil {
		return Receipt{}, err
	}
	if op == nil {
		return Receipt{}, denied
	}
	if op.State != opUnknown {
		return Receipt{}, changed
	}
	if op.Kind == "reply" && !s.grant.Reply || op.Kind != "reply" && !s.grant.Manage {
		return Receipt{}, forbidden
	}
	c, err := s.detail(ctx, id)
	if err != nil {
		return Receipt{}, err
	}
	state := opRejected
	if submitted {
		state = opSuccess
		if op.Kind == "reply" {
			if messageID < 1 || messageID >= 2147483647 {
				return Receipt{}, invalid
			}
			var raw struct {
				Payload []upstreamMessage `json:"payload"`
			}
			path := s.convURL(id) + "/messages?before=" + strconv.FormatInt(messageID+1, 10)
			if err := s.call(ctx, path, nil, &raw); err != nil {
				return Receipt{}, err
			}
			ok := false
			for _, v := range raw.Payload {
				m, visible := v.public(s.grant, id)
				if visible && m.ID == messageID && m.Side == "out" && v.Sender.ID == op.AgentID && m.CreatedAt >= op.CreatedAt.Unix()-10 && s.mac("reply", strings.TrimSpace(v.Text)) == op.BodyMAC {
					ok = true
					break
				}
			}
			if !ok {
				return Receipt{}, fail(409, "MESSAGE_NOT_VERIFIED")
			}
		} else {
			if op.Kind == "claim" && !c.Mine || op.Kind == "status" && s.mac("intent", s.scope(id), op.UserID, "status", command{Revision: op.Revision, Status: c.Status}) != op.IntentMAC {
				return Receipt{}, changed
			}
			messageID = 0
		}
	} else if messageID != 0 || !s.grant.Manage {
		return Receipt{}, forbidden
	}
	if err = finish(db, op, state, messageID, s.grant.UserID); err != nil {
		return Receipt{}, err
	}
	return op.Receipt, nil
}

func respondError(err error) *problem {
	var p *problem
	if errors.As(err, &p) {
		return p
	}
	return unavailable
}
