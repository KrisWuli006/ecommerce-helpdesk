package support

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tencent/WeKnora/internal/amazon"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Article struct {
	Version    string     `json:"version,omitempty"`
	ChunkID    string     `json:"chunk_id"`
	DocumentID string     `json:"document_id"`
	KBID       string     `json:"knowledge_base_id"`
	KBName     string     `json:"knowledge_base"`
	Title      string     `json:"title"`
	Content    string     `json:"content"`
	Index      int        `json:"chunk_index"`
	Page       int        `json:"page,omitempty"`
	Category   string     `json:"category,omitempty"`
	Specs      []SpecItem `json:"specs,omitempty"`
}
type Knowledge interface {
	Search(context.Context, Grant, string) ([]Article, error)
	Source(context.Context, Grant, string) (*Article, error)
}
type Authenticator func(context.Context) (Actor, bool)
type API struct {
	orders       *amazon.Client
	path         string
	db           *gorm.DB
	client       *client
	knowledge    Knowledge
	completer    CopilotModel
	authenticate Authenticator
}

func New(path string, db *gorm.DB, authenticate Authenticator, k Knowledge) *API {
	return &API{path: path, db: db, client: newClient(), knowledge: k, authenticate: authenticate, orders: amazon.New()}
}

type publicBinding struct {
	Amazon    *amazon.View `json:"amazon,omitempty"`
	Review    bool         `json:"amazon_review,omitempty"`
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	Reply     bool         `json:"reply"`
	Manage    bool         `json:"manage"`
	Knowledge bool         `json:"knowledge"`
}

func reject(c *gin.Context, err error) {
	p := respondError(err)
	if p.RetryAfter > 0 {
		c.Header("Retry-After", strconv.Itoa(p.RetryAfter))
	}
	c.AbortWithStatusJSON(p.Status, gin.H{"success": false, "error": gin.H{"code": p.Code, "message": p.Code}, "retry_after": p.RetryAfter})
}
func respond(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}
func parse(c *gin.Context, dest any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 24*1024)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(dest) != nil || decoder.Decode(new(any)) != io.EOF {
		reject(c, invalid)
		return false
	}
	return true
}
func positive(s string, defaultVal int64) (int64, error) {
	if s == "" {
		return defaultVal, nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 1 || n > math.MaxInt32 || strconv.FormatInt(n, 10) != s {
		return 0, invalid
	}
	return n, nil
}
func validKey(s string) bool {
	u, e := uuid.Parse(s)
	return e == nil && u != uuid.Nil && u.String() == s
}
func (a *API) Register(v1 *gin.RouterGroup, viewer, contributor gin.HandlerFunc) {
	group := v1.Group("/support", viewer, func(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() })
	group.GET("/bindings", a.bindings)
	group.POST("/bindings/:binding/amazon/inbound", contributor, a.scoped(a.inbound, true))
	group.GET("/amazon/connections", a.merchantRoute(a.merchantList))
	group.POST("/amazon/oauth/complete", contributor, a.merchantRoute(a.completeMerchant))
	for _, action := range []string{"start", "seats", "check", "disconnect"} {
		group.POST("/amazon/connections/:binding/"+action, contributor, a.merchantRoute(a.merchantChange(action)))
	}
	views := group.Group("/bindings/:binding/amazon/views")
	views.POST("", contributor, a.scoped(a.createView, true))
	views.POST("/:view/delete", contributor, a.scoped(a.deleteView, true))
	base := group.Group("/bindings/:binding/conversations")
	base.GET("", a.scoped(a.list, false))
	chat := base.Group("/:conversation")
	chat.GET("", a.scoped(a.detail, false))
	chat.GET("/messages", a.scoped(a.history, false))
	chat.GET("/preview", a.scoped(a.preview, false))
	chat.POST("/search", a.scoped(a.search, false))
	chat.POST("/playbook", contributor, a.scoped(a.playbook, true))
	chat.GET("/memory", a.scoped(a.caseMemory, false))
	chat.POST("/memory/policy-cases", contributor, a.scoped(a.policyCases, true))
	chat.POST("/memory/recall", a.scoped(a.recall, false))
	chat.POST("/memory", contributor, a.scoped(a.updateMemory, true))
	chat.POST("/amazon/order", contributor, a.scoped(a.amazonOrder, true))
	chat.POST("/copilot", contributor, a.scoped(a.copilot, true))
	chat.POST("/copilot/review", contributor, a.scoped(a.reviewDraft, true))
	chat.GET("/snippets", a.scoped(a.snippets, false))
	chat.GET("/sources/:chunk", a.scoped(a.source, false))
	for endpoint, kind := range map[string]string{"replies": "reply", "claim": "claim", "status": "status"} {
		chat.POST("/"+endpoint, contributor, a.scoped(a.action(kind), true))
	}
	chat.GET("/replies/:key", a.scoped(a.receipt, false))
	chat.POST("/replies/:key/reconcile", contributor, a.scoped(a.review, true))
}

func (a *API) grants(c *gin.Context) ([]Grant, bool) {
	if a.authenticate == nil {
		reject(c, denied)
		return nil, false
	}
	actor, ok := a.authenticate(c.Request.Context())
	if !ok {
		reject(c, denied)
		return nil, false
	}
	conf, err := loadConfig(a.path)
	if err != nil {
		reject(c, fail(503, "BINDING_CONFIG_ERROR"))
		return nil, false
	}
	return a.allowedSeats(c.Request.Context(), conf.grants(actor), c.Param("binding")), true
}
func (a *API) bindings(c *gin.Context) {
	grants, ok := a.grants(c)
	if !ok {
		return
	}
	result := []publicBinding{}
	for _, g := range grants {
		result = append(result, publicBinding{ID: g.ID, Name: g.Name, Reply: g.Reply, Manage: g.Manage, Knowledge: len(g.KnowledgeBases) > 0, Amazon: g.Amazon.View(), Review: g.AmazonReview})
	}
	respond(c, result)
}

type actionHandler func(*gin.Context, *session, int64) error

func (a *API) scoped(handler actionHandler, write bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		grants, ok := a.grants(c)
		if !ok {
			return
		}
		for _, g := range grants {
			if g.ID != c.Param("binding") {
				continue
			}
			if write && !g.Actor.Writer {
				reject(c, forbidden)
				return
			}
			token, err := g.secret(a.path)
			if err != nil {
				reject(c, fail(503, "BINDING_CONFIG_ERROR"))
				return
			}
			id, err := positive(c.Param("conversation"), 0)
			if err != nil {
				reject(c, err)
				return
			}
			s := &session{client: a.client, grant: g, token: token}
			ctx, cancel := context.WithTimeout(c.Request.Context(), 28*time.Second)
			defer cancel()
			c.Request = c.Request.WithContext(ctx)
			if err := s.verify(ctx, write); err != nil {
				reject(c, err)
				return
			}
			if g.managed() {
				if err := a.localAccess(ctx, s); err != nil {
					reject(c, err)
					return
				}
			}
			if err := handler(c, s, id); err != nil {
				reject(c, err)
			}
			return
		}
		reject(c, denied)
	}
}
func (a *API) list(c *gin.Context, s *session, _ int64) error {
	p, err := positive(c.Query("page"), 1)
	if err != nil {
		return err
	}
	r, err := s.list(c.Request.Context(), c.DefaultQuery("scope", "me"), c.DefaultQuery("status", "open"), int(p))
	if err != nil {
		return err
	}
	if s.grant.Amazon != nil && a.db != nil {
		ctx := c.Request.Context()
		// A partial outage in optional metadata must never hide the inbox.
		db := a.db.WithContext(ctx)
		s.enrichQueue(db, r.Conversations)
		if p == 1 {
			r.Views = s.queueViews(db)
		}
		if s.grant.managed() {
			if err := a.localAccess(ctx, s); err != nil {
				return err
			}
		}
	}
	respond(c, r)
	return nil
}
func (a *API) detail(c *gin.Context, s *session, id int64) error {
	r, err := s.detail(c.Request.Context(), id)
	if err != nil {
		return err
	}
	respond(c, r)
	return nil
}

// A list entry may end with an assignment event, automatic survey or
// private note. Read the last page using the same public projection as
// the thread and return only its most recent visible excerpt.
func (a *API) preview(c *gin.Context, s *session, id int64) error {
	page, err := s.history(c.Request.Context(), id, 0, 0)
	if err != nil {
		return err
	}
	var last Message
	for _, m := range page.Messages {
		if m.CreatedAt > last.CreatedAt || (m.CreatedAt == last.CreatedAt && m.ID > last.ID) {
			last = m
		}
	}
	respond(c, gin.H{"revision": page.Chat.Revision, "preview": clip(last.Content, 110)})
	return nil
}

func (a *API) history(c *gin.Context, s *session, id int64) error {
	before, err := positive(c.Query("before"), 0)
	if err != nil {
		return err
	}
	after, err := positive(c.Query("after"), 0)
	if err != nil {
		return err
	}
	ctx := c.Request.Context()
	r, err := s.history(ctx, id, before, after)
	if err != nil {
		return err
	}
	if s.grant.Reply || s.grant.Manage {
		if a.db == nil {
			return dbProblem
		}
		r.Pending, err = s.locked(a.db.WithContext(ctx), id)
		if err != nil {
			return err
		}
	}
	// Only full pages contain the current public message tail.
	if before == 0 && after == 0 && a.db != nil {
		rows, _, err := s.anchors(a.db.WithContext(ctx), id)
		if err == nil {
			r.Memory = hintFor(rows, r, s.grant.AmazonReview)
		}
	}
	respond(c, r)
	return nil
}

func receipt(c *gin.Context, r Receipt, created bool) error {
	status := 200
	switch r.State {
	case opPending, opUnknown:
		status = 202
	case opRejected:
		return fail(422, "CHATWOOT_REJECTED")
	case opSuccess:
		if created {
			status = 201
		}
	}
	c.JSON(status, gin.H{"success": true, "data": r})
	return nil
}
func (a *API) action(kind string) actionHandler {
	return func(c *gin.Context, s *session, id int64) error {
		if a.db == nil {
			return dbProblem
		}
		var cmd command
		key := c.GetHeader("Idempotency-Key")
		if !validKey(key) {
			return invalid
		}
		if !parse(c, &cmd) {
			return nil
		}
		ctx := c.Request.Context()
		r, e := s.execute(ctx, a.db.WithContext(ctx), id, key, kind, cmd)
		if e != nil {
			return e
		}
		return receipt(c, r, true)
	}
}
func (a *API) receipt(c *gin.Context, s *session, id int64) error {
	if a.db == nil {
		return dbProblem
	}
	if !validKey(c.Param("key")) {
		return invalid
	}
	ctx := c.Request.Context()
	if _, e := s.detail(ctx, id); e != nil {
		return e
	}
	op, err := s.lookup(a.db.WithContext(ctx), id, c.Param("key"))
	if err != nil {
		return err
	}
	if op == nil {
		return denied
	}
	respond(c, op.Receipt)
	return nil
}
func (a *API) review(c *gin.Context, s *session, id int64) error {
	if a.db == nil {
		return dbProblem
	}
	key := c.Param("key")
	var cmd struct {
		Outcome   string `json:"outcome"`
		MessageID int64  `json:"message_id"`
	}
	if !parse(c, &cmd) {
		return nil
	}
	if !validKey(key) || cmd.Outcome != "confirmed" && cmd.Outcome != "not_created" {
		return invalid
	}
	ctx := c.Request.Context()
	r, err := s.reconcile(ctx, a.db.WithContext(ctx), id, key, cmd.Outcome == "confirmed", cmd.MessageID)
	if err != nil {
		return err
	}
	respond(c, r)
	return nil
}

var privateTerms = []*regexp.Regexp{
	regexp.MustCompile(`[0-9]{3}-[0-9]{7}-[0-9]{7}`),
	regexp.MustCompile(`(?i)[\w.%+\-]+@[\w.\-]+\.[a-z]{2,}`),
	regexp.MustCompile(`(?i)(?:订单号?|单号|运单|tracking|order)[：:#\s-]*[a-z0-9-]{4,}`),
	regexp.MustCompile(`(?:\+?86[ -]?)?1[3-9](?:[ -]?[0-9]){9}|[0-9]{7,}`),
	regexp.MustCompile(`(?:地址[为是：: ]*|寄往|收件人[：: ]*)[^，。；;,\n]+`),
}

func (a *API) search(c *gin.Context, s *session, id int64) error {
	if a.knowledge == nil || len(s.grant.KnowledgeBases) == 0 {
		return fail(403, "NO_KNOWLEDGE_ACCESS")
	}
	var req struct {
		Query string `json:"query"`
	}
	if !parse(c, &req) {
		return nil
	}
	query := strings.TrimSpace(req.Query)
	if query == "" || utf8.RuneCountInString(query) > 300 {
		return invalid
	}
	for _, re := range privateTerms {
		query = re.ReplaceAllString(query, " ")
	}
	query = strings.Join(strings.Fields(query), " ")
	if query == "" {
		return invalid
	}
	ctx := c.Request.Context()
	if _, err := s.detail(ctx, id); err != nil {
		return err
	}
	refs, err := a.knowledge.Search(ctx, s.grant, crossLingualQuery(query))
	if err != nil {
		return fail(503, "KNOWLEDGE_SEARCH_FAILED")
	}
	if len(refs) > 5 {
		refs = refs[:5]
	}
	if refs == nil {
		refs = []Article{}
	}
	for i := range refs {
		refs[i] = annotateArticle(refs[i])
	}
	respond(c, refs)
	return nil
}
func (a *API) source(c *gin.Context, s *session, id int64) error {
	if a.knowledge == nil || len(s.grant.KnowledgeBases) == 0 {
		return denied
	}
	chunk := c.Param("chunk")
	if !slug.MatchString(chunk) {
		return invalid
	}
	ctx := c.Request.Context()
	if _, err := s.detail(ctx, id); err != nil {
		return err
	}
	ref, err := a.knowledge.Source(ctx, s.grant, chunk)
	if err != nil || ref == nil {
		return denied
	}
	record := *ref
	record.Version = articleDigest(ref)
	record = annotateArticle(record)
	respond(c, record)
	return nil
}
