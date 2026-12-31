package support

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const base = "/api/v1/support/bindings/main/conversations"
const conv = base + "/7"

type fixture struct {
	router   *gin.Engine
	config   string
	document Config
	api      *API
	db       *gorm.DB
	actor    Actor
	writes   atomic.Int64
	reads    atomic.Int64
	handler  func(http.ResponseWriter, *http.Request) bool
}

func (f *fixture) save(t *testing.T) {
	t.Helper()
	raw, err := json.Marshal(f.document)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(f.config, raw, 0600))
}
func setup(t *testing.T) *fixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	f := &fixture{config: filepath.Join(dir, "bindings.json"), actor: Actor{Tenant: 1, User: "tester", Writer: true}}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer demo-test-value" {
			http.Error(w, "wrong credential", http.StatusUnauthorized)
			return
		}
		if r.Method == "POST" {
			f.writes.Add(1)
		} else {
			f.reads.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		if f.handler != nil && f.handler(w, r) {
			return
		}
		switch r.URL.Path {
		case "/api/v1/profile":
			fmt.Fprint(w, `{"id":5,"access_token":"PROFILE_SECRET","accounts":[{"id":11,"status":"active"}]}`)
		case "/api/v1/accounts/11/inboxes":
			fmt.Fprint(w, `{"payload":[{"id":22}]}`)
		case "/api/v1/accounts/11/conversations":
			fmt.Fprint(w, `{"data":{"meta":{"all_count":1,"mine_count":1},"payload":[`+exampleChat+`]}}`)
		case "/api/v1/accounts/11/conversations/7":
			fmt.Fprint(w, exampleChat)
		case "/api/v1/accounts/11/conversations/7/messages":
			if r.Method == "POST" {
				fmt.Fprint(w, answer)
			} else {
				fmt.Fprint(w, `{"payload":[{"id":5,"conversation_id":7,"inbox_id":22,"private":false,"message_type":0,"content":"ask","content_type":"text","sender":{"email":"email@example.com","name":"Lee"}},{"id":6,"conversation_id":7,"inbox_id":22,"private":true,"message_type":1,"content":"PRIVATE","content_type":"text"},{"id":7,"conversation_id":7,"inbox_id":22,"private":false,"message_type":2,"content":"ACTIVITY","content_type":"text"},{"id":8,"conversation_id":7,"inbox_id":22,"private":false,"message_type":0,"content":"DELETED","content_type":"text","content_attributes":{"deleted":true}},{"id":9,"conversation_id":7,"inbox_id":22,"message_type":1,"content":"MISSING_PRIVATE","content_type":"text"}]}`)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(upstream.Close)
	f.document = Config{Bindings: []Binding{{ID: "main", Name: "Test shop", BaseURL: upstream.URL, AccountID: 11, InboxID: 22, TenantID: 1, KnowledgeBases: []string{"kb-1"}, Members: []Member{{UserID: "tester", AgentID: 5, TokenFile: "first.token", Reply: true, Manage: true}}}}}
	f.save(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "first.token"), []byte("demo-test-value\n"), 0600))
	db, err := gorm.Open(sqlite.Open(filepath.Join(dir, "test.db")+"?_busy_timeout=7000"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	provider, err := db.DB()
	require.NoError(t, err)
	provider.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = provider.Close() })
	up, err := os.ReadFile("../../migrations/sqlite/000063_support_operations.up.sql")
	require.NoError(t, err)
	require.NoError(t, db.Exec(string(up)).Error)
	anchors, err := os.ReadFile("../../migrations/sqlite/000064_support_case_anchors.up.sql")
	require.NoError(t, err)
	require.NoError(t, db.Exec(string(anchors)).Error)
	policyIndex, err := os.ReadFile("../../migrations/sqlite/000065_support_policy_cases.up.sql")
	require.NoError(t, err)
	require.NoError(t, db.Exec(string(policyIndex)).Error)
	grantsDDL, err := os.ReadFile("../../migrations/sqlite/000066_support_merchant_grants.up.sql")
	require.NoError(t, err)
	require.NoError(t, db.Exec(string(grantsDDL)).Error)
	viewsDDL, err := os.ReadFile("../../migrations/sqlite/000067_support_queue_views.up.sql")
	require.NoError(t, err)
	require.NoError(t, db.Exec(string(viewsDDL)).Error)
	f.db = db
	f.api = New(f.config, db, func(context.Context) (Actor, bool) { return f.actor, f.actor.User != "" }, nil)
	f.router = gin.New()
	next := func(c *gin.Context) { c.Next() }
	f.api.Register(f.router.Group("/api/v1"), next, next)
	return f
}

const exampleChat = `{"id":7,"account_id":11,"inbox_id":22,"status":"open","can_reply":true,"updated_at":123.125,"meta":{"sender":{"id":8,"email":"secret@example.com","name":"Lee"},"assignee":{"id":5,"name":"Agent"},"assignee_type":"User","channel":"Channel::WebWidget"},"messages":[{"id":6,"conversation_id":7,"inbox_id":22,"private":true,"message_type":1,"content":"PRIVATE","content_type":"text"}]}`
const answer = `{"id":11,"inbox_id":22,"conversation_id":7,"content":"demo","content_type":"text","message_type":1,"sender":{"id":5},"private":false,"created_at":2300000000}`

func (f *fixture) do(method, path, key string, data any) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(data)
	r := httptest.NewRequest(method, path, bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, r)
	return w
}
func (f *fixture) get(path string) *httptest.ResponseRecorder { return f.do("GET", path, "", nil) }
func (f *fixture) rev(t *testing.T) string {
	w := f.get(conv)
	require.Equal(t, 200, w.Code, w.Body.String())
	var data struct{ Data Chat }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &data))
	require.Len(t, data.Data.Revision, 64)
	return data.Data.Revision
}
func TestBindingAndTenantIsolation(t *testing.T) {
	f := setup(t)
	w := f.get("/api/v1/support/bindings")
	require.Equal(t, 200, w.Code)
	require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	for _, secret := range []string{"token", "127.0.0.1", "account_id", "user_id", "kb-1"} {
		require.NotContains(t, w.Body.String(), secret)
	}
	f.actor.Tenant = 77
	require.Equal(t, 404, f.get(conv).Code)
	f.actor = Actor{Tenant: 1, User: "other"}
	require.Equal(t, 404, f.get(conv).Code)
	require.Equal(t, int64(0), f.reads.Load())
	f.actor = Actor{Tenant: 1, User: "tester"}
	f.document.Bindings[0].Members[0].AgentID = 4
	f.save(t)
	require.Equal(t, 404, f.get(conv).Code)
}
func TestConfigRejectsAmbiguityAndUnsafeOrigins(t *testing.T) {
	f := setup(t)
	b := f.document.Bindings[0]
	for _, origin := range []string{"http://external.example", "https://bad@example.org", "https://example.org/x", "file:///server", "https://example.org?x=1"} {
		f.document.Bindings[0].BaseURL = origin
		f.save(t)
		_, err := loadConfig(f.config)
		require.Error(t, err)
	}
	f.document.Bindings = []Binding{b, b}
	f.document.Bindings[1].ID = "other"
	f.save(t)
	_, err := loadConfig(f.config)
	require.Error(t, err)
	f.document.Bindings = []Binding{b}
	f.document.Bindings[0].Members[0].TokenFile = "../first.token"
	f.save(t)
	_, err = loadConfig(f.config)
	require.Error(t, err)
	empty, e := loadConfig("")
	require.NoError(t, e)
	require.Empty(t, empty.Bindings)
}
func TestInboxReadsDenyPrivateAndUnknownFields(t *testing.T) {
	f := setup(t)
	w := f.get(base + "?scope=me&status=open&page=1")
	require.Equal(t, 200, w.Code)
	require.NotContains(t, w.Body.String(), "PRIVATE")
	require.NotContains(t, w.Body.String(), "secret@example.com")
	m := f.get(conv + "/messages")
	require.Equal(t, 200, m.Code)
	for _, unsafe := range []string{"PROFILE_SECRET", "@example", "PRIVATE", "ACTIVITY", "DELETED", "MISSING_PRIVATE"} {
		require.NotContains(t, m.Body.String(), unsafe)
	}
	var r struct{ Data chatPage }
	require.NoError(t, json.Unmarshal(m.Body.Bytes(), &r))
	require.Len(t, r.Data.Messages, 1)
	require.Equal(t, "ask", r.Data.Messages[0].Content)
	require.Equal(t, int64(5), r.Data.Before)
	require.Equal(t, int64(9), r.Data.After)
	require.Zero(t, f.writes.Load())
}
func TestWrongUpstreamScopeNeverReturned(t *testing.T) {
	f := setup(t)
	f.handler = func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, "/7") {
			fmt.Fprint(w, strings.ReplaceAll(exampleChat, `"inbox_id":22`, `"inbox_id":66`))
			return true
		}
		return false
	}
	require.Equal(t, 404, f.get(conv+"/messages").Code)
	f.handler = func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, "/messages") {
			fmt.Fprint(w, `{"payload":[{"id":44,"conversation_id":99,"inbox_id":22,"private":false,"content_type":"text","message_type":0,"content":"FOREIGN"}]}`)
			return true
		}
		return false
	}
	w := f.get(conv + "/messages")
	require.Equal(t, 404, w.Code)
	require.NotContains(t, w.Body.String(), "FOREIGN")
}
func TestViewerAndReadOnlyNeverWrite(t *testing.T) {
	f := setup(t)
	rev := f.rev(t)
	f.actor.Writer = false
	for _, action := range []string{"replies", "claim", "status"} {
		w := f.do("POST", conv+"/"+action, uuid.NewString(), command{Revision: rev, Text: "demo"})
		require.Equal(t, 403, w.Code)
	}
	f.actor.Writer = true
	f.document.Bindings[0].Members[0].Reply = false
	f.save(t)
	require.Equal(t, 403, f.do("POST", conv+"/replies", uuid.NewString(), command{Revision: rev, Text: "demo"}).Code)
	require.Zero(t, f.writes.Load())
}
func TestMessageIdempotencyAndStaleness(t *testing.T) {
	f := setup(t)
	rev := f.rev(t)
	k := uuid.NewString()
	body := command{Revision: rev, Text: "demo"}
	require.Equal(t, 409, f.do("POST", conv+"/replies", k, command{Revision: strings.Repeat("0", 64), Text: "demo"}).Code)
	for range 2 {
		w := f.do("POST", conv+"/replies", k, body)
		require.Equal(t, 201, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), `"message_id":11`)
	}
	require.Equal(t, 409, f.do("POST", conv+"/replies", k, command{Revision: rev, Text: "different"}).Code)
	require.Equal(t, 409, f.do("POST", conv+"/replies", uuid.NewString(), body).Code)
	require.Equal(t, int64(1), f.writes.Load())
	out := f.get(conv + "/replies/" + k)
	require.Equal(t, 200, out.Code)
	require.NotContains(t, out.Body.String(), "demo")
}
func TestConcurrentReplyAtMostOnce(t *testing.T) {
	f := setup(t)
	body := command{Revision: f.rev(t), Text: "demo"}
	var wg sync.WaitGroup
	var accepted atomic.Int64
	for range 8 {
		wg.Go(func() {
			w := f.do("POST", conv+"/replies", uuid.NewString(), body)
			if w.Code == 201 {
				accepted.Add(1)
			} else if w.Code != 409 {
				t.Errorf("unexpected %d: %s", w.Code, w.Body.String())
			}
		})
	}
	wg.Wait()
	require.Equal(t, int64(1), accepted.Load())
	require.Equal(t, int64(1), f.writes.Load())
}
func TestInvalidInputsAndUnexpectedParameters(t *testing.T) {
	f := setup(t)
	for _, path := range []string{base + "?scope=invalid", base + "?status=paused", base + "?page=-1", conv + "/messages?after=2&before=4", conv + "/messages?before=x", base + "/-2/messages"} {
		require.Equal(t, 400, f.get(path).Code, path)
	}
	rev := f.rev(t)
	for _, payload := range []any{map[string]any{"revision": rev, "text": "demo", "private": false}, command{Revision: rev, Text: strings.Repeat("中", 2001)}, command{Revision: rev, Text: " \n  "}} {
		require.Equal(t, 400, f.do("POST", conv+"/replies", uuid.NewString(), payload).Code)
	}
	require.Equal(t, 400, f.do("POST", conv+"/replies", "", command{Revision: rev, Text: "ok"}).Code)
	require.Zero(t, f.writes.Load())
}
func TestUnknownBlocksAndReconciles(t *testing.T) {
	f := setup(t)
	body := command{Revision: f.rev(t), Text: "demo"}
	k := uuid.NewString()
	f.handler = func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method == "POST" {
			w.WriteHeader(503)
			fmt.Fprint(w, "DO_NOT_EXPOSE")
			return true
		}
		if strings.HasSuffix(r.URL.Path, "/messages") {
			fmt.Fprint(w, `{"payload":[`+answer+`]}`)
			return true
		}
		return false
	}
	r := f.do("POST", conv+"/replies", k, body)
	require.Equal(t, 202, r.Code)
	require.NotContains(t, r.Body.String(), "DO_NOT_EXPOSE")
	require.Contains(t, r.Body.String(), "unknown")
	require.Equal(t, 409, f.do("POST", conv+"/replies", uuid.NewString(), body).Code)
	path := conv + "/replies/" + k + "/reconcile"
	require.Equal(t, 409, f.do("POST", path, "", map[string]any{"outcome": "confirmed", "message_id": 13}).Code)
	verified := f.do("POST", path, "", map[string]any{"outcome": "confirmed", "message_id": 11})
	require.Equal(t, 200, verified.Code, verified.Body.String())
	require.Contains(t, verified.Body.String(), "accepted")
	require.Equal(t, int64(1), f.writes.Load())
}
func TestInterruptedReservationAndExplicitRelease(t *testing.T) {
	f := setup(t)
	body := command{Revision: f.rev(t), Text: "demo"}
	k := uuid.NewString()
	f.handler = func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method == "POST" {
			fmt.Fprint(w, `{}`)
			return true
		}
		return false
	}
	require.Equal(t, 202, f.do("POST", conv+"/replies", k, body).Code)
	require.NoError(t, f.db.Model(&operation{}).Where("request_id = ?", k).Updates(map[string]any{"state": opPending, "updated_at": time.Now().Add(-3 * time.Minute)}).Error)
	require.Contains(t, f.get(conv+"/messages").Body.String(), opUnknown)
	require.Equal(t, 200, f.do("POST", conv+"/replies/"+k+"/reconcile", "", map[string]string{"outcome": "not_created"}).Code)
	f.handler = nil
	require.Equal(t, 201, f.do("POST", conv+"/replies", uuid.NewString(), body).Code)
}
func TestRetryAfterAndNoRedirect(t *testing.T) {
	f := setup(t)
	f.handler = func(w http.ResponseWriter, r *http.Request) bool {
		w.Header().Set("Retry-After", "21")
		w.WriteHeader(429)
		return true
	}
	w := f.get(conv)
	require.Equal(t, 429, w.Code)
	require.Equal(t, "21", w.Header().Get("Retry-After"))
	f.handler = func(w http.ResponseWriter, r *http.Request) bool { http.Redirect(w, r, "/other", 307); return true }
	require.Equal(t, 503, f.get(conv).Code)
	require.Equal(t, int64(2), f.reads.Load())
}

type kbStub struct{ query string }

func (k *kbStub) Search(_ context.Context, g Grant, q string) ([]Article, error) {
	k.query = q
	return []Article{{Title: g.KnowledgeBases[0]}}, nil
}
func (k *kbStub) Source(_ context.Context, _ Grant, _ string) (*Article, error) { return nil, denied }
func TestScopedKnowledgeSearch(t *testing.T) {
	f := setup(t)
	kb := &kbStub{}
	f.api.knowledge = kb
	w := f.do("POST", conv+"/search", "", map[string]string{"query": "换货 13800001111 订单号: TX12345678 user@example.org"})
	require.Equal(t, 200, w.Code, w.Body.String())
	require.Equal(t, "换货", kb.query)
	require.Contains(t, w.Body.String(), "kb-1")
	require.Zero(t, f.writes.Load())
	f.document.Bindings[0].KnowledgeBases = nil
	f.save(t)
	require.Equal(t, 403, f.do("POST", conv+"/search", "", map[string]string{"query": "不应搜索"}).Code)
	require.Equal(t, "换货", kb.query)
}
func TestMigrationDownUp(t *testing.T) {
	f := setup(t)
	for _, step := range []string{"down", "up"} {
		raw, err := os.ReadFile("../../migrations/sqlite/000063_support_operations." + step + ".sql")
		require.NoError(t, err)
		require.NoError(t, f.db.Exec(string(raw)).Error)
		require.Equal(t, step == "up", f.db.Migrator().HasTable(&operation{}))
	}
}

func TestPreviewUsesLastPublicMessageNotActivityOrNotes(t *testing.T) {
	f := setup(t)
	w := f.get(conv + "/preview")
	require.Equal(t, 200, w.Code)
	var out struct{ Data map[string]string }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
	require.Equal(t, map[string]string{"preview": "ask", "revision": f.rev(t)}, out.Data)
	require.NotContains(t, w.Body.String(), "PRIVATE")
	f.actor.Tenant = 77
	require.Equal(t, 404, f.get(conv+"/preview").Code)
	require.Zero(t, f.writes.Load())
}
