package support

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/amazon"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm/clause"
)

const (
	merchantBrowser = "__Host-isle-amazon-flow"
	merchantTicket  = "__Host-isle-amazon-return"
	merchantPage    = "/platform/amazon/connections"
)

var closedFlow = fail(409, "AMAZON_AUTH_EXPIRED")

func merchantProblem(err error) error {
	switch {
	case errors.Is(err, amazon.ErrLimited):
		return &problem{Status: 429, Code: "AMAZON_LIMITED", RetryAfter: 60}
	case errors.Is(err, amazon.ErrNotParticipating), errors.Is(err, amazon.ErrScope):
		return fail(422, "AMAZON_MARKET_NOT_ACTIVE")
	case errors.Is(err, amazon.ErrConfig):
		return oauthSetup
	case errors.Is(err, amazon.ErrAccess), errors.Is(err, amazon.ErrRevoked):
		return fail(403, "AMAZON_AUTH_DENIED")
	default:
		return fail(503, "AMAZON_UNAVAILABLE")
	}
}
func secretState() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
func privateReturnHeaders(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("X-Frame-Options", "DENY")
}
func flowCookie(c *gin.Context, name, value string, seconds int) {
	http.SetCookie(c.Writer, &http.Cookie{Name: name, Value: value, MaxAge: seconds, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
}
func sameOrigin(c *gin.Context, app *amazon.App) bool {
	return strings.EqualFold("https://"+c.Request.Host, app.Origin()) && c.GetHeader("Origin") == app.Origin()
}

// Register before bearer authentication. These two GETs are a narrow browser
// bridge, not a grant API. No application data or tokens are returned here.
// Exchange is always on the separate, authenticated POST below.
func RegisterAmazonReturns(r *gin.Engine) {
	r.GET(amazon.LoginPath, merchantBridge("login"))
	r.GET(amazon.CallbackPath, merchantBridge("callback"))
}
func merchantBridge(phase string) gin.HandlerFunc {
	return func(c *gin.Context) {
		privateReturnHeaders(c)
		raw := c.Request.URL.RawQuery
		c.Request.URL.RawQuery = ""
		c.Request.RequestURI = c.Request.URL.Path
		failed := func() { c.Redirect(http.StatusSeeOther, merchantPage+"?result=restart") }
		app, err := amazon.LoadApp()
		if err != nil || len(raw) > 5200 || !strings.EqualFold("https://"+c.Request.Host, app.Origin()) {
			failed()
			return
		}
		browser, err := c.Cookie(merchantBrowser)
		if err != nil || len(browser) != 43 {
			failed()
			return
		}
		q, err := url.ParseQuery(raw)
		if err != nil || q.Get("error") != "" {
			failed()
			return
		}
		body, err := app.PackReturn(browser, phase, q, time.Now())
		if err != nil || len(body) > 3600 {
			failed()
			return
		}
		flowCookie(c, merchantTicket, body, 240)
		c.Redirect(http.StatusSeeOther, merchantPage+"/return")
	}
}

func (a *API) startMerchant(c *gin.Context, b Binding, actor Actor, previous merchantGrant) error {
	app, err := amazon.LoadApp()
	if err != nil {
		return oauthSetup
	}
	if !sameOrigin(c, app) {
		return fail(403, "AMAZON_ORIGIN_MISMATCH")
	}
	db := a.db.WithContext(c.Request.Context())
	state, browser := secretState(), secretState()
	now := time.Now().UTC()
	flow := merchantFlow{
		Scope: b.merchantScope(), TenantID: actor.Tenant, UserID: actor.User, BindingID: b.ID,
		BrowserHash: fingerprint(browser, app.Identity()), StateHash: fingerprint(state), Basis: previous.Version,
		Phase: "consent", ExpiresAt: now.Add(10 * time.Minute),
	}
	if db.Where("expires_at < ?", now).Delete(&merchantFlow{}).Error != nil {
		return dbProblem
	}
	if db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "scope"}}, UpdateAll: true}).Create(&flow).Error != nil {
		return dbProblem
	}
	flowCookie(c, merchantTicket, "", -1)
	flowCookie(c, merchantBrowser, browser, 600)
	respond(c, gin.H{"next_url": app.ConsentURL(*b.Amazon, state)})
	return nil
}

func (a *API) completeMerchant(c *gin.Context, actor Actor, cfg Config) error {
	var payload struct{}
	if !parse(c, &payload) {
		return nil
	}
	app, err := amazon.LoadApp()
	if err != nil {
		return oauthSetup
	}
	if !sameOrigin(c, app) {
		return fail(403, "AMAZON_ORIGIN_MISMATCH")
	}
	browser, e1 := c.Cookie(merchantBrowser)
	blob, e2 := c.Cookie(merchantTicket)
	if e1 != nil || e2 != nil || len(browser) != 43 {
		return closedFlow
	}
	now := time.Now().UTC()
	ticket, err := app.ReadReturn(browser, blob, now)
	if err != nil {
		return closedFlow
	}
	db := a.db.WithContext(c.Request.Context())
	var flow merchantFlow
	q := db.Where("browser_hash = ? AND user_id = ? AND tenant_id = ? AND expires_at > ?", fingerprint(browser, app.Identity()), actor.User, actor.Tenant, now).Limit(1).Find(&flow)
	if q.Error != nil {
		return dbProblem
	}
	if q.RowsAffected != 1 || !now.Before(flow.ExpiresAt) {
		return closedFlow
	}
	b, ok := merchantFor(cfg, actor, flow.BindingID)
	if !ok || flow.Scope != b.merchantScope() || b.Amazon.Mode != amazon.ModeOAuth {
		return denied
	}
	if ticket.Seller != b.Amazon.SellerID {
		return fail(403, "AMAZON_SELLER_MISMATCH")
	}
	previous, err := loadMerchant(db, b)
	if err != nil {
		return err
	}
	if previous.Version != flow.Basis {
		return merchantChanged
	}
	cas := db.Model(&merchantFlow{}).Where("scope = ? AND phase = ? AND state_hash = ? AND browser_hash = ? AND expires_at > ?", flow.Scope, flow.Phase, flow.StateHash, flow.BrowserHash, now)
	if ticket.Phase == "login" {
		if flow.Phase != "consent" {
			return closedFlow
		}
		state := secretState()
		next, err := app.ContinueURL(*b.Amazon, ticket.Callback, ticket.AmazonState, state)
		if err != nil {
			return closedFlow
		}
		updated := cas.Updates(map[string]any{"state_hash": fingerprint(state), "phase": "confirm"})
		if updated.Error != nil {
			return dbProblem
		}
		if updated.RowsAffected != 1 {
			return closedFlow
		}
		flowCookie(c, merchantTicket, "", -1)
		respond(c, gin.H{"next_url": next})
		return nil
	}
	if ticket.Phase != "callback" || flow.StateHash != fingerprint(ticket.State) {
		return closedFlow
	}
	// Consume once before contacting LWA. The authorization code is never
	// copied into a row, a JSON response or a retry queue.
	consume := cas.Delete(&merchantFlow{})
	if consume.Error != nil {
		return dbProblem
	}
	if consume.RowsAffected != 1 {
		return closedFlow
	}
	flowCookie(c, merchantTicket, "", -1)
	flowCookie(c, merchantBrowser, "", -1)
	ctx := c.Request.Context()
	sealed, _, err := a.orders.Exchange(ctx, app, *b.Amazon, flow.Scope, ticket.Code)
	if err != nil {
		return merchantProblem(err)
	}
	if err = a.verifyMerchant(ctx, b, actor); err != nil {
		return err
	}
	current, err := amazon.LoadApp()
	if err != nil || current.Identity() != app.Identity() {
		return oauthSetup
	}
	if _, err = current.Profile(*b.Amazon, flow.Scope, sealed); err != nil {
		return oauthSetup
	}
	next := previous
	next.AuthorizedAt, next.CheckedAt = now, now
	next.State, next.Sealed, next.SeatKeys = merchantReady, sealed, "[]"
	if err = saveMerchant(db, previous, next, actor, "connected"); err != nil {
		return err
	}
	a.orders.Forget(b.TenantID, *b.Amazon)
	view, err := a.merchantProjection(ctx, b)
	if err != nil {
		return err
	}
	respond(c, gin.H{"connection": view})
	return nil
}
