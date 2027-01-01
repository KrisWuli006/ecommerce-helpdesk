package support

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Tencent/WeKnora/internal/amazon"
)

type problem struct {
	Status     int
	Code       string
	RetryAfter int
}

func (p *problem) Error() string            { return p.Code }
func fail(status int, code string) *problem { return &problem{Status: status, Code: code} }

var (
	denied      = fail(404, "NOT_VISIBLE")
	invalid     = fail(400, "INVALID_INPUT")
	unavailable = fail(503, "CHATWOOT_UNAVAILABLE")
	malformed   = fail(502, "CHATWOOT_RESPONSE_INVALID")
	changed     = fail(409, "CONVERSATION_CHANGED")
	forbidden   = fail(403, "ACTION_FORBIDDEN")
)

type client struct {
	http    *http.Client
	checked sync.Map
}
type inboundFlags struct {
	IMAP                *bool `json:"imap_enabled"`
	NeedsRenewal        bool  `json:"reauthorization_required"`
	ForwardingAvailable bool  `json:"forwarding_enabled"`
}
type session struct {
	mail inboundFlags
	*client
	grant Grant
	token string
}

func newClient() *client {
	// Do not forward the Authorization header to redirects, or replay a POST
	// through a redirect. Ignore process proxy settings for this privileged link.
	transport := &http.Transport{MaxIdleConns: 24, MaxIdleConnsPerHost: 8, IdleConnTimeout: 60 * time.Second, TLSHandshakeTimeout: 6 * time.Second}
	return &client{http: &http.Client{Transport: transport, Timeout: 12 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (s *session) accountURL() string { return "/accounts/" + strconv.FormatInt(s.grant.AccountID, 10) }
func (s *session) convURL(id int64) string {
	return s.accountURL() + "/conversations/" + strconv.FormatInt(id, 10)
}

// A single short retry smooths over a dropped idle connection or a temporary
// gateway failure. Never replay a channel mutation, an authentication failure,
// a redirect, a rate limit, or an upstream response with an explicit delay.
func (s *session) doChannel(req *http.Request) (*http.Response, error) {
	resp, err := s.http.Do(req)
	if req.Method != http.MethodGet || req.Context().Err() != nil {
		return resp, err
	}
	if err != nil {
		if !errors.Is(err, io.EOF) && !errors.Is(err, syscall.ECONNRESET) && !errors.Is(err, syscall.ECONNREFUSED) {
			return resp, err
		}
	} else {
		if resp.Header.Get("Retry-After") != "" || (resp.StatusCode != 502 && resp.StatusCode != 503 && resp.StatusCode != 504) {
			return resp, nil
		}
		resp.Body.Close()
	}
	timer := time.NewTimer(200 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-req.Context().Done():
		return nil, req.Context().Err()
	case <-timer.C:
		return s.http.Do(req.Clone(req.Context()))
	}
}

func (s *session) call(ctx context.Context, path string, body, output any) error {
	method := http.MethodGet
	var buf io.Reader
	if body != nil {
		method = http.MethodPost
		raw, err := json.Marshal(body)
		if err != nil {
			return invalid
		}
		buf = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.grant.BaseURL+"/api/v1"+path, buf)
	if err != nil {
		return unavailable
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.doChannel(req)
	if err != nil {
		return unavailable
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 401:
		return fail(503, "AGENT_CREDENTIAL_INVALID")
	case 403, 404:
		return denied
	case 400, 422:
		return fail(422, "CHATWOOT_REJECTED")
	case 429:
		seconds, _ := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After")))
		if seconds <= 0 {
			if at, e := http.ParseTime(resp.Header.Get("Retry-After")); e == nil {
				seconds = int(time.Until(at)/time.Second) + 1
			}
		}
		if seconds < 1 {
			seconds = 10
		}
		return &problem{429, "RATE_LIMITED", seconds}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return unavailable
	}
	if output == nil {
		return nil
	}
	const limit = 8 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(data) > limit || json.Unmarshal(data, output) != nil {
		return malformed
	}
	return nil
}

// Chatwoot profile contains tokens and private fields. Decode only the few
// fields used for binding, and never forward the original response.
func (s *session) verify(ctx context.Context, force bool) error {
	g := s.grant
	key := fmt.Sprintf("%d/%s/%s", g.TenantID, g.ID, g.UserID)
	fingerprint := sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%d:%d:%s", g.BaseURL, g.AccountID, g.InboxID, g.AgentID, s.token)))
	type verification struct {
		hash    [32]byte
		expires time.Time
	}
	// An Amazon inbox must still be the configured email address even if
	// an administrator changed it underneath the current session.
	if saved, ok := s.checked.Load(key); ok && !force && g.Amazon == nil {
		v := saved.(verification)
		if time.Now().Before(v.expires) && fingerprint == v.hash {
			return nil
		}
	}
	s.checked.Delete(key)
	var me struct {
		ID       int64 `json:"id"`
		Accounts []struct {
			ID     int64  `json:"id"`
			Status string `json:"status"`
		} `json:"accounts"`
	}
	if err := s.call(ctx, "/profile", nil, &me); err != nil {
		return err
	}
	if me.ID != g.AgentID {
		return denied
	}
	member := false
	for _, account := range me.Accounts {
		if account.ID == g.AccountID && account.Status == "active" {
			member = true
			break
		}
	}
	if !member {
		return denied
	}
	var inboxes struct {
		Payload []struct {
			ID      int64  `json:"id"`
			Channel string `json:"channel_type"`
			Email   string `json:"email"`
			inboundFlags
		} `json:"payload"`
	}
	if err := s.call(ctx, s.accountURL()+"/inboxes", nil, &inboxes); err != nil {
		return err
	}
	for _, i := range inboxes.Payload {
		if i.ID == g.InboxID {
			if g.Amazon != nil {
				s.mail = i.inboundFlags
				if i.Channel != "Channel::Email" || !strings.EqualFold(i.Email, g.Amazon.Mailbox) {
					return denied
				}
				return nil
			}
			s.checked.Store(key, verification{fingerprint, time.Now().Add(30 * time.Second)})
			return nil
		}
	}
	return denied
}

type upstreamMessage struct {
	ID           int64           `json:"id"`
	Inbox        int64           `json:"inbox_id"`
	Conversation int64           `json:"conversation_id"`
	Type         json.RawMessage `json:"message_type"`
	Private      *bool           `json:"private"`
	ContentType  string          `json:"content_type"`
	Text         string          `json:"content"`
	Timestamp    int64           `json:"created_at"`
	Sender       person          `json:"sender"`
	Status       string          `json:"status"`
	Attrs        struct {
		Deleted bool `json:"deleted"`
		Email   struct {
			Subject string `json:"subject"`
		} `json:"email"`
	} `json:"content_attributes"`
	Attachments []struct {
		FileType string `json:"file_type"`
	} `json:"attachments"`
}
type person struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}
type meta struct {
	Sender       person `json:"sender"`
	Assignee     person `json:"assignee"`
	AssigneeType string `json:"assignee_type"`
	Channel      string `json:"channel"`
}
type upstreamChat struct {
	ID              int64             `json:"id"`
	Account         int64             `json:"account_id"`
	Inbox           int64             `json:"inbox_id"`
	Meta            meta              `json:"meta"`
	Status          string            `json:"status"`
	CanReply        bool              `json:"can_reply"`
	LastActivity    int64             `json:"last_activity_at"`
	WaitingSince    int64             `json:"waiting_since"`
	Labels          []string          `json:"labels"`
	Messages        []upstreamMessage `json:"messages"`
	LastNonActivity *upstreamMessage  `json:"last_non_activity_message"`
}
type Message struct {
	ID         int64  `json:"id"`
	Side       string `json:"side"`
	Content    string `json:"content"`
	CreatedAt  int64  `json:"created_at"`
	Sender     string `json:"sender"`
	Attachment bool   `json:"attachment"`
	Status     string `json:"status,omitempty"`
}
type Chat struct {
	LastIncoming    int64      `json:"-"`
	Triage          *queueHint `json:"triage,omitempty"`
	CanDraft        bool       `json:"can_draft"`
	ID              int64      `json:"id"`
	Customer        string     `json:"customer"`
	Channel         string     `json:"channel"`
	Assignee        string     `json:"assignee"`
	Mine            bool       `json:"mine"`
	Unassigned      bool       `json:"unassigned"`
	Status          string     `json:"status"`
	Preview         string     `json:"preview"`
	LastActivity    int64      `json:"last_activity_at"`
	WaitingSince    int64      `json:"waiting_since"`
	Labels          []string   `json:"labels"`
	CanReply        bool       `json:"can_reply"`
	CanClaim        bool       `json:"can_claim"`
	CanChangeStatus bool       `json:"can_change_status"`
	Revision        string     `json:"revision"`
}
type listPage struct {
	Views         []queueView `json:"views,omitempty"`
	Conversations []Chat      `json:"conversations"`
	Page          int         `json:"page"`
	More          bool        `json:"more"`
}
type chatPage struct {
	candidate amazon.Candidate
	Memory    *caseHint `json:"memory,omitempty"`
	Chat      Chat      `json:"conversation"`
	Messages  []Message `json:"messages"`
	Before    int64     `json:"before"`
	After     int64     `json:"after"`
	More      bool      `json:"more"`
	Pending   *Receipt  `json:"pending,omitempty"`
}

func clip(text string, limit int) string {
	r := []rune(strings.TrimSpace(text))
	if len(r) > limit {
		return string(r[:limit]) + "…"
	}
	return string(r)
}

func (v upstreamMessage) public(g Grant, id int64) (Message, bool) {
	if v.ID <= 0 || v.Inbox != g.InboxID || v.Conversation != id || v.Private == nil || *v.Private || v.Attrs.Deleted {
		return Message{}, false
	}
	var side string
	switch string(v.Type) {
	case "0", `"incoming"`:
		side = "in"
	case "1", `"outgoing"`:
		side = "out"
	default:
		return Message{}, false
	}
	text := ""
	if v.ContentType == "text" || v.ContentType == "input_text" || v.ContentType == "input_textarea" ||
		(g.Amazon != nil && side == "in" && v.ContentType == "incoming_email") {
		text = clip(v.Text, 12000)
	}
	attached := len(v.Attachments) > 0
	if text == "" && !attached {
		return Message{}, false
	}
	status := ""
	switch v.Status {
	case "sent", "delivered", "read", "failed":
		status = v.Status
	}
	sender := clip(v.Sender.Name, 80)
	if g.Amazon != nil {
		text = maskedMail(text)
		sender = maskedMail(sender)
	}
	return Message{ID: v.ID, Side: side, Content: text, CreatedAt: v.Timestamp, Sender: sender, Status: status, Attachment: attached}, true
}
func (s *session) project(c upstreamChat) (Chat, error) {
	g := s.grant
	if c.Account != g.AccountID || c.Inbox != g.InboxID || c.ID <= 0 {
		return Chat{}, denied
	}
	if g.Amazon != nil {
		if c.Meta.Channel != "Channel::Email" {
			return Chat{}, denied
		}
		c.Meta.Sender.Name = maskedMail(c.Meta.Sender.Name)
	}
	var preview string
	var last, template, incoming int64
	// A delayed activity entry (assignment, resolution, etc.) can replace
	// messages[0] even when the underlying discussion has not changed. Use the
	// latest non-activity event after the same inbox/privacy checks. Only its
	// numeric ID is used for public templates; never show their content.
	candidates := c.Messages
	if c.LastNonActivity != nil {
		candidates = append(candidates, *c.LastNonActivity)
	}
	for _, m := range candidates {
		if m.Inbox == g.InboxID && m.Conversation == c.ID && m.Private != nil && !*m.Private && !m.Attrs.Deleted &&
			(string(m.Type) == "3" || string(m.Type) == `"template"`) && m.ID > template {
			template = m.ID
		}
		if p, ok := m.public(g, c.ID); ok && p.ID > last {
			last = p.ID
			incoming = 0
			if p.Side == "in" {
				incoming = p.ID
			}
			preview = p.Content
			if preview == "" && p.Attachment {
				preview = "[附件]"
			}
		}
	}
	mine := c.Meta.Assignee.ID == g.AgentID && c.Meta.AssigneeType == "User"
	unassigned := c.Meta.Assignee.ID == 0 && c.Meta.AssigneeType == ""
	// Do not hash raw private messages, delivery receipts or profile data into
	// the client-visible revision. A new message, public edit, ownership change
	// or configuration change must invalidate any existing draft.
	// Fall back to activity time for older Chatwoot responses with no
	// visible message marker. Ownership and status are always checked.
	var fallback int64
	if last == 0 && template == 0 {
		fallback = c.LastActivity
	}
	version, _ := json.Marshal([]any{g.ID, g.TenantID, g.BaseURL, g.AccountID, g.InboxID, g.KnowledgeBases, g.CopilotModelID, g.AgentID, g.Reply, g.Manage, g.Amazon, g.AmazonReview, g.DelegationVersion, c.ID, c.Status, c.CanReply, c.Meta.Assignee.ID, c.Meta.AssigneeType, fallback, template, last, preview})
	revision := fmt.Sprintf("%x", sha256.Sum256(version))
	return Chat{LastIncoming: incoming, ID: c.ID, Customer: clip(c.Meta.Sender.Name, 80), Channel: strings.TrimPrefix(c.Meta.Channel, "Channel::"), Assignee: clip(c.Meta.Assignee.Name, 80), Mine: mine,
		Unassigned: unassigned, Status: c.Status, Preview: clip(preview, 110), LastActivity: c.LastActivity, WaitingSince: c.WaitingSince, Labels: c.Labels,
		CanReply:        g.Amazon == nil && g.Reply && mine && c.CanReply && c.Status == "open",
		CanDraft:        g.Amazon != nil && g.AmazonReview && mine && c.Status == "open",
		CanClaim:        g.Manage && unassigned && c.Status == "open",
		CanChangeStatus: g.Manage && mine && (c.Status == "open" || c.Status == "resolved"),
		Revision:        revision}, nil
}
func (s *session) list(ctx context.Context, scope, status string, page int) (listPage, error) {
	if scope != "me" && scope != "unassigned" && scope != "all" || status != "open" && status != "resolved" || page < 1 || page > 10000 {
		return listPage{}, invalid
	}
	q := url.Values{"inbox_id": {strconv.FormatInt(s.grant.InboxID, 10)}, "assignee_type": {scope}, "status": {status}, "page": {strconv.Itoa(page)}}
	var items struct {
		Data struct {
			Payload []upstreamChat `json:"payload"`
			Meta    struct {
				All        int `json:"all_count"`
				Mine       int `json:"mine_count"`
				Unassigned int `json:"unassigned_count"`
			} `json:"meta"`
		} `json:"data"`
	}
	if err := s.call(ctx, s.accountURL()+"/conversations?"+q.Encode(), nil, &items); err != nil {
		return listPage{}, err
	}
	if items.Data.Payload == nil {
		return listPage{}, malformed
	}
	out := listPage{Conversations: []Chat{}, Page: page}
	for _, row := range items.Data.Payload {
		v, err := s.project(row)
		if err != nil {
			return listPage{}, err
		}
		if v.Status != status || scope == "me" && !v.Mine || scope == "unassigned" && !v.Unassigned {
			continue
		}
		out.Conversations = append(out.Conversations, v)
	}
	total := items.Data.Meta.All
	if scope == "me" {
		total = items.Data.Meta.Mine
	} else if scope == "unassigned" {
		total = items.Data.Meta.Unassigned
	}
	// Chatwoot pages can be configured; only emptiness is portable on later pages.
	out.More = len(items.Data.Payload) > 0 && (page > 1 || len(items.Data.Payload) < total)
	return out, nil
}
func (s *session) detail(ctx context.Context, id int64) (Chat, error) {
	var raw upstreamChat
	if err := s.call(ctx, s.convURL(id), nil, &raw); err != nil {
		return Chat{}, err
	}
	if raw.ID != id {
		return Chat{}, denied
	}
	return s.project(raw)
}
func (s *session) history(ctx context.Context, id, before, after int64) (chatPage, error) {
	if id <= 0 || before < 0 || after < 0 || before > 0 && after > 0 {
		return chatPage{}, invalid
	}
	c, err := s.detail(ctx, id)
	if err != nil {
		return chatPage{}, err
	}
	q := url.Values{"filter_internal_messages": {"true"}}
	if before > 0 {
		q.Set("before", strconv.FormatInt(before, 10))
	}
	if after > 0 {
		q.Set("after", strconv.FormatInt(after, 10))
	}
	var m struct {
		Payload []upstreamMessage `json:"payload"`
	}
	if err = s.call(ctx, s.convURL(id)+"/messages?"+q.Encode(), nil, &m); err != nil {
		return chatPage{}, err
	}
	if m.Payload == nil {
		return chatPage{}, malformed
	}
	out := chatPage{Chat: c, Messages: []Message{}}
	limit := 20
	if after > 0 {
		limit = 100
	}
	out.More = len(m.Payload) >= limit
	for _, v := range m.Payload {
		if v.Inbox != s.grant.InboxID || v.Conversation != id || v.ID <= 0 {
			return chatPage{}, denied
		}
		if v.ID > out.After {
			out.After = v.ID
		}
		if out.Before == 0 || v.ID < out.Before {
			out.Before = v.ID
		}
		if p, ok := v.public(s.grant, id); ok {
			if s.grant.Amazon != nil && p.Side == "in" && p.Content != "" {
				// Content is emitted only after masking. Matching includes the
				// mail subject but never a private note, attachment or raw HTML.
				out.candidate.Observe(v.Text)
				out.candidate.Observe(v.Attrs.Email.Subject)
			}
			out.Messages = append(out.Messages, p)
		}
	}
	return out, nil
}
func definitive(e error) bool {
	var p *problem
	return errors.As(e, &p) && (p == denied || p.Status == 429 || p.Code == "AGENT_CREDENTIAL_INVALID" || p.Code == "CHATWOOT_REJECTED")
}
