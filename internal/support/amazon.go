package support

import (
	"errors"
	"net/http"
	"regexp"

	"github.com/Tencent/WeKnora/internal/amazon"
	"github.com/gin-gonic/gin"
)

var mailAddress = regexp.MustCompile(`(?i)[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}`)

func maskedMail(text string) string {
	return mailAddress.ReplaceAllString(amazon.Mask(text), "[email]")
}

// The caller supplies a revision, not an Amazon ID. Resolve the candidate
// only from visible incoming messages on the latest page of this exact thread.
// Neither order numbers nor the upstream seller account are URL parameters here.
func (a *API) amazonOrder(c *gin.Context, s *session, id int64) error {
	store := s.grant.Amazon
	if store == nil || !s.grant.AmazonReview || !s.grant.Actor.Writer {
		return forbidden
	}
	if c.Request.URL.RawQuery != "" {
		return invalid
	}
	var request struct {
		Revision string `json:"revision"`
	}
	if !parse(c, &request) {
		return nil
	}
	if len(request.Revision) != 64 {
		return invalid
	}
	ctx := c.Request.Context()
	page, err := s.history(ctx, id, 0, 0)
	if err != nil {
		return err
	}
	if !page.Chat.CanDraft {
		return forbidden
	}
	if page.Chat.Revision != request.Revision {
		return changed
	}
	if store.Mode == amazon.ModeInbox {
		return fail(409, "AMAZON_INBOX_ONLY")
	}
	switch page.candidate.State() {
	case "multiple":
		return fail(409, "AMAZON_MULTIPLE_ORDERS")
	case "missing":
		return fail(422, "AMAZON_NO_ORDER")
	}
	var summary amazon.Summary
	if store.Mode == amazon.ModeOAuth {
		summary, err = a.delegatedOrder(ctx, s, page.candidate)
	} else {
		summary, err = a.orders.Lookup(ctx, s.grant.TenantID, a.path, *store, page.candidate)
	}
	if err != nil {
		switch {
		case errors.Is(err, amazon.ErrRevoked), errors.Is(err, amazon.ErrConfig), errors.Is(err, amazon.ErrAccess):
			return fail(503, "AMAZON_GRANT_REQUIRED")
		case errors.Is(err, amazon.ErrMismatch), errors.Is(err, amazon.ErrScope):
			return fail(422, "AMAZON_ORDER_NOT_VERIFIED")
		case errors.Is(err, amazon.ErrLimited):
			return &problem{Status: http.StatusTooManyRequests, Code: "AMAZON_LIMITED", RetryAfter: 5}
		default:
			return fail(503, "AMAZON_UNAVAILABLE")
		}
	}
	// A lookup may cross a credential rotation, tenant revocation or transfer.
	// Recheck the local binding and remote owner before returning its projection.
	if err := a.recheck(ctx, s, page.Chat); err != nil {
		return err
	}
	latest, err := s.history(ctx, id, 0, 0)
	if err != nil {
		return err
	}
	if latest.Chat.Revision != page.Chat.Revision || !latest.Chat.CanDraft || latest.candidate != page.candidate {
		return changed
	}
	if a.db == nil {
		return dbProblem
	}
	if err := s.recordCheck(a.db.WithContext(ctx), latest); err != nil {
		return err
	}
	respond(c, summary)
	return nil
}
