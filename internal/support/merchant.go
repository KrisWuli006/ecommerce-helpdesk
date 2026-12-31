package support

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Tencent/WeKnora/internal/amazon"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	merchantReady   = "connected"
	merchantActive  = "delegated"
	merchantPaused  = "paused"
	merchantGone    = "disconnected"
	merchantExpired = "reauthorize"
	noGrant         = "none"
)

var merchantChanged = fail(409, "AMAZON_CONNECTION_CHANGED")
var oauthSetup = fail(503, "AMAZON_OAUTH_CONFIG_REQUIRED")

// One record per workspace + store/channel + named authorizer. Account
// information lives in the sealed grant, not in a CRM or an agent response.
type merchantGrant struct {
	Scope        string `gorm:"primaryKey"`
	TenantID     uint64
	BindingID    string
	Version      string
	State        string
	Sealed       string
	SeatKeys     string
	AuthorizedAt time.Time
	CheckedAt    time.Time
	UpdatedAt    time.Time
}

func (merchantGrant) TableName() string { return "support_merchant_grants" }

type merchantFlow struct {
	Scope       string `gorm:"primaryKey"`
	TenantID    uint64
	BindingID   string
	UserID      string
	BrowserHash string
	StateHash   string
	Phase       string
	Basis       string
	ExpiresAt   time.Time
}

func (merchantFlow) TableName() string { return "support_merchant_flows" }

type merchantEvent struct {
	ID        string    `gorm:"primaryKey" json:"-"`
	Scope     string    `json:"-"`
	TenantID  uint64    `json:"-"`
	BindingID string    `json:"-"`
	ActorID   string    `json:"-"`
	Action    string    `json:"action"`
	SeatCount int       `json:"seat_count"`
	CreatedAt time.Time `json:"at"`
}

func (merchantEvent) TableName() string { return "support_merchant_events" }

type merchantSeat struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Review bool   `json:"review"`
	Manage bool   `json:"manage"`
	Active bool   `json:"active"`
}
type merchantView struct {
	CanCheckMail        bool            `json:"can_check_mail"`
	NotificationAddress string          `json:"notification_address,omitempty"`
	Binding             string          `json:"binding"`
	Name                string          `json:"name"`
	Site                string          `json:"site"`
	Mode                string          `json:"mode"`
	Version             string          `json:"version"`
	State               string          `json:"state"`
	MaskedSeller        string          `json:"masked_seller"`
	Market              string          `json:"marketplace_id"`
	Profile             *amazon.Profile `json:"profile,omitempty"`
	Central             string          `json:"seller_central,omitempty"`
	AuthorizedAt        *time.Time      `json:"authorized_at,omitempty"`
	CheckedAt           *time.Time      `json:"checked_at,omitempty"`
	RenewAt             *time.Time      `json:"renew_at,omitempty"`
	Seats               []merchantSeat  `json:"seats"`
	Events              []merchantEvent `json:"events"`
	Draft               bool            `json:"draft_app,omitempty"`
}

func (b Binding) managed() bool {
	return b.Amazon != nil && (b.Amazon.Mode == amazon.ModeOAuth || b.Amazon.Mode == amazon.ModeDemo && b.Amazon.Authorizer != "")
}
func (b Binding) merchantScope() string {
	a := b.Amazon
	return fingerprint("merchant-v1", b.TenantID, b.ID, b.BaseURL, b.AccountID, b.InboxID, a.Mode, a.SellerID, a.MarketplaceID, a.Mailbox, a.Authorizer)
}

// Changing an agent ID, allowed actions or accessible KBs requires a new
// selection, instead of silently broadening a merchant's previous approval.
func (b Binding) seatKey(m Member) string {
	return fingerprint("seat-v1", b.merchantScope(), m.UserID, m.AgentID, m.DisplayName, m.Manage, m.AmazonReview, b.KnowledgeBases, b.SnippetCodes, b.Amazon.IncludeActions)
}
func (r merchantGrant) keys() []string {
	var keys []string
	if json.Unmarshal([]byte(r.SeatKeys), &keys) != nil {
		return nil
	}
	return keys
}
func (r merchantGrant) expired() bool {
	return !r.AuthorizedAt.IsZero() && !time.Now().Before(r.AuthorizedAt.Add(365*24*time.Hour))
}
func (r merchantGrant) linked() bool {
	return r.State == merchantReady || r.State == merchantActive || r.State == merchantPaused
}
func loadMerchant(db *gorm.DB, b Binding) (merchantGrant, error) {
	if db == nil || !b.managed() {
		return merchantGrant{}, dbProblem
	}
	var record merchantGrant
	scope := b.merchantScope()
	q := db.Where("scope = ? AND tenant_id = ? AND binding_id = ?", scope, b.TenantID, b.ID).Limit(1).Find(&record)
	if q.Error != nil {
		return merchantGrant{}, dbProblem
	}
	if q.RowsAffected == 0 {
		record = merchantGrant{Scope: scope, TenantID: b.TenantID, BindingID: b.ID, State: merchantGone, Version: noGrant, SeatKeys: "[]"}
	}
	return record, nil
}
func readProfile(b Binding, r merchantGrant) (amazon.Profile, error) {
	store := *b.Amazon
	if store.Mode == amazon.ModeDemo {
		currency, language := "USD", "en_US"
		if store.View().Site == "UK" {
			currency, language = "GBP", "en_GB"
		}
		return amazon.Profile{StoreName: b.Name, Site: store.View().Site, Currency: currency, Language: language, Participating: true}, nil
	}
	app, err := amazon.LoadApp()
	if err != nil {
		return amazon.Profile{}, err
	}
	return app.Profile(store, r.Scope, r.Sealed)
}
func (g Grant) seatApproved(r merchantGrant) bool {
	for _, m := range g.Members {
		if m.UserID == g.UserID && m.AgentID == g.AgentID {
			return slices.Contains(r.keys(), g.seatKey(m))
		}
	}
	return false
}
func (a *API) allowedSeats(ctx context.Context, grants []Grant, binding string) []Grant {
	visible := make([]Grant, 0, len(grants))
	for _, g := range grants {
		if binding != "" && g.ID != binding {
			continue
		}
		if g.managed() {
			if a.db == nil {
				continue
			}
			r, err := loadMerchant(a.db.WithContext(ctx), g.Binding)
			if err != nil || r.State != merchantActive || r.expired() || !g.seatApproved(r) {
				continue
			}
			if _, err = readProfile(g.Binding, r); err != nil {
				continue
			}
			g.DelegationVersion = r.Version
		}
		visible = append(visible, g)
	}
	return visible
}

// Every change uses a version precondition and records an event in the same
// transaction. A late callback cannot restore credentials after a disconnect.
func saveMerchant(db *gorm.DB, previous merchantGrant, next merchantGrant, actor Actor, action string) error {
	next.Version = uuid.NewString()
	next.UpdatedAt = time.Now().UTC()
	return db.Transaction(func(tx *gorm.DB) error {
		var q *gorm.DB
		if previous.Version == noGrant {
			q = tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&next)
		} else {
			q = tx.Model(&merchantGrant{}).Where("scope = ? AND version = ?", previous.Scope, previous.Version).
				Select("version", "state", "sealed", "seat_keys", "authorized_at", "checked_at", "updated_at").Updates(&next)
		}
		if q.Error != nil {
			return dbProblem
		}
		if q.RowsAffected != 1 {
			return merchantChanged
		}
		event := merchantEvent{ID: uuid.NewString(), Scope: next.Scope, TenantID: next.TenantID, BindingID: next.BindingID, ActorID: actor.User, Action: action, SeatCount: len(next.keys()), CreatedAt: next.UpdatedAt}
		if tx.Create(&event).Error != nil {
			return dbProblem
		}
		if tx.Where("scope = ?", previous.Scope).Delete(&merchantFlow{}).Error != nil {
			return dbProblem
		}
		return nil
	})
}

func (a *API) merchantProjection(ctx context.Context, b Binding) (merchantView, error) {
	db := a.db.WithContext(ctx)
	record, err := loadMerchant(db, b)
	if err != nil {
		return merchantView{}, err
	}
	store := b.Amazon
	v := merchantView{Binding: b.ID, Name: b.Name, Site: store.View().Site, Mode: store.Mode, Version: record.Version, State: record.State,
		MaskedSeller: "••••" + store.SellerID[max(0, len(store.SellerID)-4):], Market: store.MarketplaceID, Seats: []merchantSeat{}, Events: []merchantEvent{}}
	// Only the named seller sees the routing address. This is not the
	// forwarding destination, customer relay alias, or mailbox credential.
	v.NotificationAddress = store.Mailbox
	if store.Mode == amazon.ModeOAuth {
		v.Central = store.SellerCentral()
		app, err := amazon.LoadApp()
		if err != nil {
			v.State = "setup"
		} else {
			v.Draft = app.Draft()
		}
	}
	if record.linked() && v.State != "setup" {
		profile, err := readProfile(b, record)
		switch {
		case record.expired():
			v.State = merchantExpired
		case err != nil:
			v.State = "setup"
		default:
			v.Profile = &profile
			v.AuthorizedAt = &record.AuthorizedAt
			v.CheckedAt = &record.CheckedAt
			if store.Mode == amazon.ModeOAuth {
				renewal := record.AuthorizedAt.Add(365 * 24 * time.Hour)
				v.RenewAt = &renewal
			}
		}
	}
	for i, m := range b.Members {
		key := b.seatKey(m)
		if m.UserID == store.Authorizer && (m.Manage || m.AmazonReview) && v.State == merchantActive && slices.Contains(record.keys(), key) {
			v.CanCheckMail = true
		}
		label := strings.TrimSpace(m.DisplayName)
		if label == "" {
			label = fmt.Sprintf("Agent %d · %d", i+1, m.AgentID)
		}
		v.Seats = append(v.Seats, merchantSeat{Key: key, Label: label, Manage: m.Manage, Review: m.AmazonReview, Active: v.State == merchantActive && slices.Contains(record.keys(), key)})
	}
	if db.Where("scope = ?", record.Scope).Select("action, seat_count, created_at").Order("created_at DESC").Limit(5).Find(&v.Events).Error != nil {
		return v, dbProblem
	}
	if v.State == merchantActive && !slices.ContainsFunc(v.Seats, func(s merchantSeat) bool { return s.Active }) {
		v.State = merchantPaused
	}
	return v, nil
}

func merchantFor(cfg Config, actor Actor, id string) (Binding, bool) {
	for _, b := range cfg.Bindings {
		if !b.Disabled && b.TenantID == actor.Tenant && b.ID == id && b.managed() && actor.Writer && actor.User != "" && b.Amazon.Authorizer == actor.User {
			return b, true
		}
	}
	return Binding{}, false
}

type merchantHandler func(*gin.Context, Actor, Config) error

// A workspace admin cannot impersonate a merchant. Only an active, explicitly
// designated authorizer can see the store's private connection surface.
func (a *API) merchantRoute(handler merchantHandler) gin.HandlerFunc {
	return func(c *gin.Context) {
		privateReturnHeaders(c)
		if a.db == nil || a.authenticate == nil {
			reject(c, denied)
			return
		}
		if c.Request.URL.RawQuery != "" {
			reject(c, invalid)
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), 28*time.Second)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		actor, ok := a.authenticate(ctx)
		if !ok || actor.User == "" || actor.Tenant == 0 {
			reject(c, denied)
			return
		}
		cfg, err := loadConfig(a.path)
		if err != nil {
			reject(c, fail(503, "BINDING_CONFIG_ERROR"))
			return
		}
		if err = handler(c, actor, cfg); err != nil {
			reject(c, err)
		}
	}
}

func (a *API) merchantList(c *gin.Context, actor Actor, cfg Config) error {
	views := []merchantView{}
	for _, b := range cfg.Bindings {
		if b.Disabled || !b.managed() || !actor.Writer || b.TenantID != actor.Tenant || b.Amazon.Authorizer != actor.User {
			continue
		}
		v, err := a.merchantProjection(c.Request.Context(), b)
		if err != nil {
			return err
		}
		views = append(views, v)
	}
	respond(c, views)
	return nil
}

func (a *API) verifyMerchant(ctx context.Context, b Binding, actor Actor) error {
	current, ok := a.authenticate(ctx)
	if !ok || current != actor {
		return denied
	}
	cfg, err := loadConfig(a.path)
	if err != nil {
		return denied
	}
	after, ok := merchantFor(cfg, actor, b.ID)
	if !ok || fingerprint(after) != fingerprint(b) {
		return denied
	}
	return nil
}

func (a *API) delegatedOrder(ctx context.Context, s *session, cd amazon.Candidate) (amazon.Summary, error) {
	b := s.grant.Binding
	db := a.db.WithContext(ctx)
	row, err := loadMerchant(db, b)
	if err != nil || row.State != merchantActive || row.expired() || row.Version != s.grant.DelegationVersion {
		return amazon.Summary{}, amazon.ErrAccess
	}
	app, err := amazon.LoadApp()
	if err != nil {
		return amazon.Summary{}, err
	}
	result, err := a.orders.LookupAuthorized(ctx, app, b.TenantID, *b.Amazon, row.Scope, row.Sealed, cd)
	if errors.Is(err, amazon.ErrRevoked) {
		a.expireMerchant(db, row, s.grant.Actor, *b.Amazon)
	}
	return result, err
}
func (a *API) expireMerchant(db *gorm.DB, record merchantGrant, actor Actor, s amazon.Store) error {
	next := record
	next.State, next.Sealed, next.SeatKeys = merchantExpired, "", "[]"
	if err := saveMerchant(db, record, next, actor, "reauthorize"); err != nil {
		return err
	}
	a.orders.Forget(record.TenantID, s)
	return nil
}

func (a *API) merchantChange(kind string) merchantHandler {
	return func(c *gin.Context, actor Actor, cfg Config) error {
		action := kind
		b, ok := merchantFor(cfg, actor, c.Param("binding"))
		if !ok {
			return denied
		}
		ctx := c.Request.Context()
		db := a.db.WithContext(ctx)
		var req struct {
			Version string   `json:"version"`
			Seats   []string `json:"seats"`
		}
		if !parse(c, &req) {
			return nil
		}
		if req.Version == "" || action != "seats" && req.Seats != nil {
			return invalid
		}
		previous, err := loadMerchant(db, b)
		if err != nil {
			return err
		}
		if previous.Version != req.Version {
			return merchantChanged
		}
		next := previous
		switch action {
		case "start":
			if b.Amazon.Mode != amazon.ModeDemo {
				return a.startMerchant(c, b, actor, previous)
			}
			now := time.Now().UTC()
			next.State, next.SeatKeys, next.Sealed = merchantReady, "[]", ""
			next.AuthorizedAt, next.CheckedAt = now, now
			action = "demo_connected"
		case "disconnect":
			if previous.Version == noGrant {
				// Also invalidate an in-progress first authorization.
				next.AuthorizedAt, next.CheckedAt = time.Now().UTC(), time.Now().UTC()
			}
			next.State, next.Sealed, next.SeatKeys = merchantGone, "", "[]"
		case "seats":
			if !previous.linked() || previous.expired() || req.Seats == nil {
				return forbidden
			}
			if len(req.Seats) > len(b.Members) {
				return invalid
			}
			if len(req.Seats) > 0 {
				if _, err := readProfile(b, previous); err != nil {
					return oauthSetup
				}
			}
			allowed := map[string]bool{}
			for _, m := range b.Members {
				allowed[b.seatKey(m)] = true
			}
			for _, id := range req.Seats {
				if !allowed[id] {
					return invalid
				}
				delete(allowed, id)
			}
			keys, _ := json.Marshal(req.Seats)
			next.SeatKeys = string(keys)
			next.State = merchantActive
			if len(req.Seats) == 0 {
				next.State = merchantPaused
			}
		case "check":
			if !previous.linked() || previous.expired() {
				return forbidden
			}
			if b.Amazon.Mode == amazon.ModeOAuth {
				app, err := amazon.LoadApp()
				if err != nil {
					return oauthSetup
				}
				if time.Since(previous.CheckedAt) < 60*time.Second {
					return &problem{Status: 429, Code: "AMAZON_LIMITED", RetryAfter: 60}
				}
				blob, err := a.orders.Recheck(ctx, app, b.TenantID, *b.Amazon, previous.Scope, previous.Sealed)
				if errors.Is(err, amazon.ErrRevoked) || errors.Is(err, amazon.ErrNotParticipating) {
					if err = a.expireMerchant(db, previous, actor, *b.Amazon); err != nil {
						return err
					}
					return fail(409, "AMAZON_REAUTHORIZE")
				}
				if err != nil {
					return merchantProblem(err)
				}
				next.Sealed = blob
			}
			next.CheckedAt = time.Now().UTC()
		default:
			return invalid
		}
		if err := a.verifyMerchant(ctx, b, actor); err != nil {
			return err
		}
		if err = saveMerchant(db, previous, next, actor, action); err != nil {
			return err
		}
		if action == "disconnect" {
			a.orders.Forget(b.TenantID, *b.Amazon)
		}
		v, err := a.merchantProjection(ctx, b)
		if err != nil {
			return err
		}
		respond(c, gin.H{"connection": v})
		return nil
	}
}
