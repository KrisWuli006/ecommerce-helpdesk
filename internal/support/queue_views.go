package support

import (
	"slices"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Never record free-form text. Labels are generated in the reader's locale.
// "mine" is evaluated relative to that reader, not the creator of the view.
type queueFilter struct {
	Intent    string `json:"intent"`
	Ownership string `json:"ownership"`
	Urgency   string `json:"urgency"`
	Handoff   string `json:"handoff"`
	Ordering  string `json:"ordering"`
}

func (f queueFilter) valid() bool {
	return slices.Contains([]string{"any", "returns", "shipping", "product", "order", "invoice", "other"}, f.Intent) &&
		slices.Contains([]string{"any", "mine", "unassigned"}, f.Ownership) &&
		slices.Contains([]string{"any", "due", "late", "soon", "waiting"}, f.Urgency) &&
		slices.Contains([]string{"any", "pending", "review", "missing"}, f.Handoff) &&
		slices.Contains([]string{"deadline", "recent", "waiting"}, f.Ordering) &&
		!(f.Intent == "any" && f.Ownership == "any" && f.Urgency == "any" && f.Handoff == "any" && f.Ordering == "deadline")
}

type queueView struct {
	ID         string      `json:"id" gorm:"primaryKey"`
	TenantID   uint64      `json:"-"`
	BindingID  string      `json:"binding"`
	Scope      string      `json:"-"`
	Creator    string      `json:"-"`
	Visibility string      `json:"visibility"`
	Filter     queueFilter `json:"filter" gorm:"embedded"`
	Signature  string      `json:"-"`
	CreatedAt  time.Time   `json:"-"`
	Removable  bool        `json:"removable" gorm:"-"`
}

func (queueView) TableName() string { return "support_queue_views" }
func (s *session) viewScope() string {
	return fingerprint("store-views/v1", s.caseScope(0), s.grant.Amazon.Authorizer)
}
func (s *session) canManageViews() bool {
	return s.grant.Amazon != nil && s.grant.Actor.Writer && (s.grant.Manage || s.grant.AmazonReview)
}
func (s *session) mayRemove(v queueView) bool {
	if !s.canManageViews() {
		return false
	}
	if v.Visibility == "team" {
		return s.grant.Manage
	}
	return v.Creator == s.grant.UserID
}
func (s *session) queueViews(db *gorm.DB) []queueView {
	var items []queueView
	if db.Where("scope = ? AND (visibility = ? OR (visibility = ? AND creator = ?))", s.viewScope(), "team", "personal", s.grant.UserID).
		Order("created_at ASC,id ASC").Limit(32).Find(&items).Error != nil {
		return nil
	}
	for i := range items {
		items[i].Removable = s.mayRemove(items[i])
	}
	return items
}
func (a *API) createView(c *gin.Context, s *session, _ int64) error {
	if !s.canManageViews() {
		return forbidden
	}
	if a.db == nil {
		return dbProblem
	}
	if c.Request.URL.RawQuery != "" {
		return invalid
	}
	var body struct {
		Filter     queueFilter `json:"filter"`
		Visibility string      `json:"visibility"`
	}
	if !parse(c, &body) {
		return nil
	}
	if !body.Filter.valid() || (body.Visibility != "team" && body.Visibility != "personal") {
		return invalid
	}
	if body.Visibility == "team" && !s.grant.Manage {
		return forbidden
	}
	db := a.db.WithContext(c.Request.Context())
	scope := s.viewScope()
	owner := s.grant.UserID
	if body.Visibility == "team" {
		owner = ""
	}
	v := queueView{ID: uuid.NewString(), Scope: scope, TenantID: s.grant.TenantID, BindingID: s.grant.ID,
		Creator: s.grant.UserID, Visibility: body.Visibility, Filter: body.Filter, Removable: true,
		Signature: fingerprint(scope, owner, body.Visibility, body.Filter)}
	if err := a.localAccess(c.Request.Context(), s); err != nil {
		return err
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		// Distinct filters can compete for the final slot. PostgreSQL needs
		// a lock even for a new scope with no existing rows. SQLite already
		// serializes writers; insert before counting to avoid lock upgrades.
		if tx.Dialector.Name() == "postgres" {
			key := fingerprint("view-limit/v1", scope, owner, body.Visibility)
			if tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", key).Error != nil {
				return dbProblem
			}
		}
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&v)
		if result.Error != nil {
			return dbProblem
		}
		if result.RowsAffected != 1 {
			return fail(409, "VIEW_EXISTS")
		}
		q := tx.Model(&queueView{}).Where("scope = ? AND visibility = ?", scope, body.Visibility)
		if body.Visibility == "personal" {
			q = q.Where("creator = ?", owner)
		}
		var count int64
		if q.Count(&count).Error != nil {
			return dbProblem
		}
		if count > 12 {
			return fail(409, "VIEW_LIMIT")
		}
		return nil
	})
	if err != nil {
		return err
	}
	respond(c, v)
	return nil
}
func (a *API) deleteView(c *gin.Context, s *session, _ int64) error {
	if !s.canManageViews() {
		return forbidden
	}
	if a.db == nil {
		return dbProblem
	}
	id := c.Param("view")
	if c.Request.URL.RawQuery != "" || !validKey(id) {
		return invalid
	}
	var empty struct{}
	if !parse(c, &empty) {
		return nil
	}
	db := a.db.WithContext(c.Request.Context())
	var item queueView
	q := db.Where("id = ? AND scope = ?", id, s.viewScope()).Limit(1).Find(&item)
	if q.Error != nil {
		return dbProblem
	}
	if q.RowsAffected != 1 || !s.mayRemove(item) {
		return denied
	}
	if err := a.localAccess(c.Request.Context(), s); err != nil {
		return err
	}
	result := db.Where("id = ? AND scope = ?", id, s.viewScope()).Delete(&queueView{})
	if result.Error != nil {
		return dbProblem
	}
	if result.RowsAffected != 1 {
		return denied
	}
	respond(c, gin.H{"id": id})
	return nil
}
