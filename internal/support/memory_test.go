package support

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type memoryKB struct {
	refs          map[string]Article
	query         string
	disableSearch bool
	duringSearch  func()
}

func (k *memoryKB) Source(_ context.Context, _ Grant, id string) (*Article, error) {
	r, ok := k.refs[id]
	if !ok {
		return nil, denied
	}
	return &r, nil
}
func (k *memoryKB) Search(_ context.Context, _ Grant, q string) ([]Article, error) {
	k.query = q
	if k.duringSearch != nil {
		k.duringSearch()
	}
	if k.disableSearch {
		return nil, errors.New("offline")
	}
	return []Article{k.refs["a"], k.refs["b"], k.refs["c"], k.refs["b"]}, nil
}
func withKB(f *fixture) *memoryKB {
	k := &memoryKB{refs: map[string]Article{
		"a": {KBID: "kb-1", DocumentID: "outdoors", ChunkID: "a", Title: "Return rules", Content: "check tags before return"},
		"b": {KBID: "kb-1", DocumentID: "rules", ChunkID: "b", Title: "Postage", Content: "postage conditions"},
		"c": {KBID: "kb-2", DocumentID: "other", ChunkID: "c", Title: "Tenant two", Content: "unrelated material"},
	}}
	f.api.knowledge = k
	return k
}
func readCase(t *testing.T, f *fixture) handoff {
	t.Helper()
	r := f.get(conv + "/memory")
	require.Equal(t, 200, r.Code, r.Body.String())
	require.Equal(t, "no-store", r.Header().Get("Cache-Control"))
	var envelope struct{ Data handoff }
	require.NoError(t, json.Unmarshal(r.Body.Bytes(), &envelope))
	return envelope.Data
}
func sourceCommand(t *testing.T, f *fixture, version int64, id string) memoryCommand {
	t.Helper()
	r := f.get(conv + "/sources/" + id)
	require.Equal(t, 200, r.Code)
	var envelope struct{ Data Article }
	require.NoError(t, json.Unmarshal(r.Body.Bytes(), &envelope))
	require.Len(t, envelope.Data.Version, 64)
	return memoryCommand{Revision: f.rev(t), Version: &version, Action: "pin", Key: id, SourceVersion: envelope.Data.Version}
}
func editCase(t *testing.T, f *fixture, version int64, action, key string) {
	t.Helper()
	cmd := memoryCommand{Revision: f.rev(t), Version: &version, Action: action, Key: key}
	r := f.do("POST", conv+"/memory", "", cmd)
	require.Equal(t, 200, r.Code, r.Body.String())
}
func recallCase(t *testing.T, f *fixture, version int64) recalledContext {
	t.Helper()
	w := f.do("POST", conv+"/memory/recall", "", gin.H{"version": version, "revision": f.rev(t), "language": "zh"})
	require.Equal(t, 200, w.Code, w.Body.String())
	var out struct{ Data recalledContext }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
	return out.Data
}

func TestHandoffRestoresOnlyVersionedEvidenceAndPendingTerms(t *testing.T) {
	f := setup(t)
	kb := withKB(f)
	require.Zero(t, readCase(t, f).Version)
	editCase(t, f, 0, "pending", "delivery")
	editCase(t, f, 1, "pending", "packaging")
	editCase(t, f, 2, "done", "delivery")
	pin := sourceCommand(t, f, 3, "a")
	require.Equal(t, 200, f.do("POST", conv+"/memory", "", pin).Code)
	require.Equal(t, 409, f.do("POST", conv+"/memory", "", pin).Code)
	// Replace the entire HTTP app, keeping only the database and authorities.
	f.api = New(f.config, f.db, f.api.authenticate, kb)
	f.router = gin.New()
	next := func(c *gin.Context) { c.Next() }
	f.api.Register(f.router.Group("/api/v1"), next, next)
	m := readCase(t, f)
	require.Equal(t, int64(4), m.Version)
	require.Equal(t, "in", m.LastSide)
	require.Equal(t, int64(5), m.IncomingID)
	require.Len(t, m.Evidence, 1)
	require.Equal(t, "current", m.Evidence[0].State)
	require.Len(t, m.Tasks, 2)
	require.Equal(t, "done", m.Tasks[0].State)
	ctx := recallCase(t, f, 4)
	require.Equal(t, "退换货 包装 吊牌", kb.query)
	require.Len(t, ctx.Pinned, 1)
	require.Len(t, ctx.Matches, 1)
	require.Equal(t, "b", ctx.Matches[0].ChunkID)
	require.False(t, ctx.Partial)
	kb.disableSearch = true
	ctx = recallCase(t, f, 4)
	require.True(t, ctx.Partial)
	require.Len(t, ctx.Pinned, 1)
	require.Empty(t, ctx.Matches)
	var events []caseAnchor
	require.NoError(t, f.db.Find(&events).Error)
	raw, _ := json.Marshal(events)
	for _, secret := range []string{"Return rules", "check tags", "ask", "PRIVATE", "@example.com", "packaging tags", "demo-test-value"} {
		require.NotContains(t, string(raw), secret)
	}
	require.Zero(t, f.writes.Load())
}
func TestPinnedEvidenceFailsClosedAfterChangeOrRevocation(t *testing.T) {
	f := setup(t)
	k := withKB(f)
	pin := sourceCommand(t, f, 0, "a")
	require.Equal(t, 200, f.do("POST", conv+"/memory", "", pin).Code)
	update := k.refs["a"]
	update.Content = "REPLACEMENT TEXT"
	k.refs["a"] = update
	next := int64(1)
	pin.Version = &next
	require.Equal(t, 409, f.do("POST", conv+"/memory", "", pin).Code)
	m := readCase(t, f)
	require.Equal(t, "changed", m.Evidence[0].State)
	require.Empty(t, m.Evidence[0].Title)
	require.Empty(t, m.Evidence[0].ChunkID)
	require.Empty(t, m.Evidence[0].SourceVersion)
	require.Equal(t, 1, recallCase(t, f, 1).Skipped)
	require.Empty(t, k.query)
	delete(k.refs, "a")
	require.Equal(t, "unavailable", readCase(t, f).Evidence[0].State)
	require.Equal(t, 404, f.do("POST", conv+"/memory", "", pin).Code)
	f.document.Bindings[0].KnowledgeBases = nil
	f.save(t)
	require.Equal(t, 403, f.do("POST", conv+"/memory/recall", "", gin.H{}).Code)
	require.NotContains(t, f.get(conv+"/memory").Body.String(), "Return rules")
	editCase(t, f, 1, "unpin", "source:1")
	require.Empty(t, readCase(t, f).Evidence)
}
func TestHandoffAcrossShiftButNotReboundInboxOrTenant(t *testing.T) {
	f := setup(t)
	editCase(t, f, 0, "pending", "delivery")
	editCase(t, f, 1, "done", "delivery")
	f.actor.User = "next-agent"
	f.document.Bindings[0].Members[0].UserID = f.actor.User
	f.document.Bindings[0].Members[0].AgentID = 99
	f.save(t)
	f.handler = func(w http.ResponseWriter, r *http.Request) bool {
		switch {
		case r.URL.Path == "/api/v1/profile":
			fmt.Fprint(w, `{"id":99,"accounts":[{"id":11,"status":"active"}]}`)
		case strings.HasSuffix(r.URL.Path, "/7"):
			fmt.Fprint(w, strings.Replace(exampleChat, `"assignee":{"id":5`, `"assignee":{"id":99`, 1))
		case strings.HasSuffix(r.URL.Path, "/messages"):
			fmt.Fprint(w, `{"payload":[{"id":50,"conversation_id":7,"inbox_id":22,"private":false,"message_type":0,"content":"new context","content_type":"text"}]}`)
		default:
			return false
		}
		return true
	}
	m := readCase(t, f)
	require.Equal(t, int64(2), m.Version)
	require.True(t, m.Writable)
	require.False(t, m.Tasks[0].Mine)
	require.Equal(t, "review", m.Tasks[0].State)
	editCase(t, f, 2, "done", "delivery")
	require.Equal(t, "done", readCase(t, f).Tasks[0].State)
	f.actor.Writer = false
	require.False(t, readCase(t, f).Writable)
	require.Equal(t, 403, f.do("POST", conv+"/memory", "", gin.H{}).Code)
	f.actor.Tenant = 9
	require.Equal(t, 404, f.get(conv+"/memory").Code)
	f.document.Bindings[0].TenantID = 9
	f.save(t)
	require.Empty(t, readCase(t, f).Tasks)
	f.actor.Tenant = 1
	f.document.Bindings[0].TenantID = 1
	f.document.Bindings[0].ID = "other"
	f.save(t)
	w := f.get(strings.Replace(conv, "/main/", "/other/", 1) + "/memory")
	require.Equal(t, 200, w.Code)
	require.NotContains(t, w.Body.String(), "delivery")
	require.Equal(t, 404, f.get(conv+"/memory").Code)
}
func TestHandoffNoFreeTextOrSilentOverwrite(t *testing.T) {
	f := setup(t)
	revision := f.rev(t)
	for _, body := range []gin.H{
		{"revision": revision, "version": 0, "action": "pending", "key": "buyer@example.com"},
		{"revision": revision, "version": 0, "action": "pending", "key": "delivery", "note": "raw"},
		{"revision": revision, "version": 0, "action": "done", "key": "delivery"},
		{"revision": revision, "action": "pending", "key": "delivery"},
		{"revision": revision, "version": 0, "action": "pin", "key": "a"},
		{"revision": revision, "version": 0, "action": "checked", "key": "order"},
	} {
		require.Equal(t, 400, f.do("POST", conv+"/memory", "", body).Code)
	}
	require.Equal(t, 409, f.do("POST", conv+"/memory", "", gin.H{"revision": strings.Repeat("x", 64), "version": 0, "action": "pending", "key": "delivery"}).Code)
	require.Equal(t, 400, f.get(conv+"/memory?tenant_id=1").Code)
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for _, key := range []string{"delivery", "packaging"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- f.do("POST", conv+"/memory", "", gin.H{"revision": revision, "version": 0, "action": "pending", "key": key}).Code
		}()
	}
	wg.Wait()
	require.ElementsMatch(t, []int{200, 409}, []int{<-codes, <-codes})
	require.Len(t, readCase(t, f).Tasks, 1)
	require.Zero(t, f.writes.Load())
}
func TestOrderMarkerRechecksVisibilityAndFreshness(t *testing.T) {
	f := setup(t)
	demoBinding(t, f)
	f.handler = demoHistory(demoID, "outdoor@shops.example", "Channel::Email")
	require.Nil(t, readCase(t, f).Order)
	r := f.do("POST", conv+"/amazon/order", "", gin.H{"revision": f.rev(t)})
	require.Equal(t, 200, r.Code, r.Body.String())
	m := readCase(t, f)
	require.Equal(t, "1001", m.Order.Suffix)
	require.Equal(t, "checked", m.Order.State)
	f.handler = demoHistory("111-2222222-3331001", "outdoor@shops.example", "Channel::Email")
	require.Equal(t, "review", readCase(t, f).Order.State)
	require.Empty(t, readCase(t, f).Order.Suffix)
	f.handler = demoHistory(demoID, "outdoor@shops.example", "Channel::Email")
	require.NoError(t, f.db.Model(&caseAnchor{}).Where("slot = ?", "order").Update("created_at", time.Now().Add(-time.Hour)).Error)
	require.Equal(t, "review", readCase(t, f).Order.State)
	f.document.Bindings[0].Members[0].AmazonReview = false
	f.save(t)
	require.Nil(t, readCase(t, f).Order)
	f.document.Bindings[0].Members[0].AmazonReview = true
	f.document.Bindings[0].Amazon.SellerID = "DEMO_OTHER"
	f.save(t)
	require.Zero(t, readCase(t, f).Version)
	var record caseAnchor
	require.NoError(t, f.db.First(&record).Error)
	body, _ := json.Marshal(record)
	require.NotContains(t, string(body), demoID)
	require.NotContains(t, string(body), "outdoor@shops")
	require.Zero(t, f.writes.Load())
}
func TestMemoryRechecksGrantAfterSlowRetrieval(t *testing.T) {
	f := setup(t)
	kb := withKB(f)
	editCase(t, f, 0, "pending", "packaging")
	kb.duringSearch = func() { f.document.Bindings[0].Members = nil; f.save(t) }
	w := f.do("POST", conv+"/memory/recall", "", gin.H{"revision": f.rev(t), "version": 1, "language": "en"})
	require.Equal(t, 404, w.Code)
	require.NotContains(t, w.Body.String(), "check tags")
}
func TestMemoryLedgerIsProjectionNotReplyText(t *testing.T) {
	f := setup(t)
	r := f.do("POST", conv+"/replies", uuid.NewString(), command{Revision: f.rev(t), Text: "never store this in memory"})
	require.Equal(t, 201, r.Code)
	m := readCase(t, f)
	require.Len(t, m.Operations, 1)
	require.Equal(t, "accepted", m.Operations[0].State)
	require.Equal(t, "reply", m.Operations[0].Kind)
	w := f.get(conv + "/memory")
	for _, term := range []string{"never store", "request_id", "body_mac", "user_id", "tester", "message_id", "PROFILE_SECRET"} {
		require.NotContains(t, w.Body.String(), term)
	}
}
func TestMemoryMigrationRoundTrip(t *testing.T) {
	f := setup(t)
	for _, step := range []string{"down", "up"} {
		index, err := os.ReadFile("../../migrations/sqlite/000065_support_policy_cases." + step + ".sql")
		require.NoError(t, err)
		if step == "down" {
			require.NoError(t, f.db.Exec(string(index)).Error)
		}
		raw, err := os.ReadFile("../../migrations/sqlite/000064_support_case_anchors." + step + ".sql")
		require.NoError(t, err)
		require.NoError(t, f.db.Exec(string(raw)).Error)
		if step == "up" {
			require.NoError(t, f.db.Exec(string(index)).Error)
		}
		require.Equal(t, step == "up", f.db.Migrator().HasIndex(&caseAnchor{}, "idx_support_policy_cases"))
		require.Equal(t, step == "up", f.db.Migrator().HasTable(&caseAnchor{}))
		require.Equal(t, step == "up", f.db.Migrator().HasColumn(&operation{}, "case_scope"))
	}
}

func TestTopicSwitchRequiresNewPolicyDecision(t *testing.T) {
	f := setup(t)
	k := withKB(f)
	editCase(t, f, 0, "topic", "exchange")
	editCase(t, f, 1, "pending", "delivery")
	editCase(t, f, 2, "done", "delivery")
	pin := sourceCommand(t, f, 3, "a")
	require.Equal(t, 200, f.do("POST", conv+"/memory", "", pin).Code)
	h := readCase(t, f)
	require.Equal(t, "exchange", h.Topic)
	require.Equal(t, "done", h.Tasks[0].State)
	require.Equal(t, "current", h.Evidence[0].State)
	editCase(t, f, 4, "topic", "return")
	h = readCase(t, f)
	require.Equal(t, "review", h.Tasks[0].State)
	require.Equal(t, "review", h.Evidence[0].State)
	require.Empty(t, h.Evidence[0].Title)
	ctx := recallCase(t, f, 5)
	require.Empty(t, ctx.Pinned)
	require.Equal(t, 1, ctx.Skipped)
	require.Contains(t, k.query, "退货退款")
	require.NotContains(t, k.query, "换货条件")
	require.Contains(t, f.get(conv+"/messages").Body.String(), `"pending":1`)
	r := f.do("POST", conv+"/memory", "", gin.H{"revision": h.Revision, "version": 5, "action": "topic", "key": "arbitrary buyer text"})
	require.Equal(t, 400, r.Code)
}

func TestHandoffLimitsConcurrentSourceSlots(t *testing.T) {
	f := setup(t)
	k := withKB(f)
	for i := 0; i < 5; i++ {
		code := fmt.Sprintf("condition-%d", i)
		k.refs[code] = Article{KBID: "kb-1", DocumentID: "policy", ChunkID: code, Title: code, Content: "demo"}
		r := f.do("POST", conv+"/memory", "", sourceCommand(t, f, int64(i), code))
		if i == 4 {
			require.Equal(t, 409, r.Code)
			require.Contains(t, r.Body.String(), "MEMORY_FULL")
		} else {
			require.Equal(t, 200, r.Code)
		}
	}
	editCase(t, f, 4, "unpin", "source:2")
	require.Equal(t, 200, f.do("POST", conv+"/memory", "", sourceCommand(t, f, 5, "condition-4")).Code)
	m := readCase(t, f)
	require.Len(t, m.Evidence, 4)
	require.Equal(t, "source:2", m.Evidence[0].Key)
}
