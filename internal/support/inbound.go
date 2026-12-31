package support

import (
	"regexp"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/amazon"
	"github.com/gin-gonic/gin"
)

// Delivery evidence is intentionally different from OAuth status. Only
// mailbox-level facts may leave this handler, not buyer identities, message
// text, arbitrary mail headers or provider secrets.
type inboundHealth struct {
	Site                string `json:"site"`
	Demo                bool   `json:"demo"`
	IMAP                *bool  `json:"imap,omitempty"`
	NeedsRenewal        bool   `json:"needs_renewal"`
	ForwardingAvailable bool   `json:"forwarding_available"`
	Sampled             int    `json:"sampled"`
	Newest              int64  `json:"newest,omitempty"`
	Incoming            int    `json:"incoming"`
	Probe               string `json:"probe,omitempty"`
}

var proofFormat = regexp.MustCompile(`^ISLE-CHECK-[A-F0-9]{16}$`)

// Never accept a mailbox, seller ID, arbitrary search query or upstream URL.
// Check up to three of the most recent open threads per invocation. Probe
// subjects are deliberately not accepted; only visible public text counts.
func (a *API) inbound(c *gin.Context, s *session, _ int64) error {
	if s.grant.Amazon == nil || (!s.grant.AmazonReview && !s.grant.Manage) {
		return forbidden
	}
	if c.Request.URL.RawQuery != "" {
		return invalid
	}
	var req struct {
		Marker string `json:"marker,omitempty"`
	}
	if !parse(c, &req) {
		return nil
	}
	if req.Marker != "" && !proofFormat.MatchString(req.Marker) {
		return invalid
	}
	ctx := c.Request.Context()
	store := s.grant.Amazon
	report := inboundHealth{Site: store.View().Site, Demo: store.Mode == amazon.ModeDemo, IMAP: s.mail.IMAP, NeedsRenewal: s.mail.NeedsRenewal, ForwardingAvailable: s.mail.ForwardingAvailable}
	if req.Marker != "" {
		report.Probe = "not_seen"
	}
	recent, err := s.list(ctx, "all", "open", 1)
	if err != nil {
		return err
	}
	now := time.Now().Unix()
	for _, chat := range recent.Conversations {
		if report.Sampled >= 3 {
			break
		}
		page, err := s.history(ctx, chat.ID, 0, 0)
		if err != nil {
			return err
		}
		if page.Chat.Status != "open" {
			continue
		}
		report.Sampled++
		for _, m := range page.Messages {
			if m.Side != "in" || m.Content == "" || m.CreatedAt < 1 || m.CreatedAt > now+60 {
				continue
			}
			report.Incoming++
			report.Newest = max(report.Newest, m.CreatedAt)
			if req.Marker != "" && m.CreatedAt >= now-15*60 && strings.TrimSpace(m.Content) == req.Marker {
				report.Probe = "seen"
			}
		}
	}
	if err = a.localAccess(ctx, s); err != nil {
		return err
	}
	respond(c, report)
	return nil
}
