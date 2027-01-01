package support

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const viewsPath = "/api/v1/support/bindings/main/amazon/views"

func queueFixture(t *testing.T) *fixture {
	f := setup(t)
	demoBinding(t, f)
	fallback := demoHistory(demoID, "outdoor@shops.example", "Channel::Email")
	f.handler = func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, "/conversations") {
			body := strings.Replace(exampleChat, "WebWidget", "Email", 1)
			body = strings.Replace(body, `"private":true,"message_type":1,"content":"PRIVATE"`, `"private":false,"message_type":0,"content_type":"incoming_email","content":"Exchange request"`, 1)
			fmt.Fprint(w, `{"data":{"payload":[`+body+`]}}`)
			return true
		}
		return fallback(w, r)
	}
	return f
}
func fetchQueue(t *testing.T, f *fixture) listPage {
	w := f.get(base + "?scope=all")
	require.Equal(t, 200, w.Code, w.Body.String())
	require.NotContains(t, w.Body.String(), "creator")
	require.NotContains(t, w.Body.String(), "DEMO_TRAIL")
	var out struct{ Data listPage }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
	return out.Data
}
func TestSavedViewsStoreFiltersNotMessages(t *testing.T) {
	f := queueFixture(t)
	conditions := queueFilter{"returns", "mine", "late", "pending", "deadline"}
	save := func(visibility string, code int) string {
		w := f.do("POST", viewsPath, "", gin.H{"visibility": visibility, "filter": conditions})
		require.Equal(t, code, w.Code, w.Body.String())
		if code != 200 {
			return ""
		}
		var data struct{ Data queueView }
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &data))
		require.Equal(t, conditions, data.Data.Filter)
		require.True(t, data.Data.Removable)
		require.NotContains(t, w.Body.String(), "tester")
		return data.Data.ID
	}
	own := save("personal", 200)
	shared := save("team", 200)
	save("personal", 409)
	views := fetchQueue(t, f).Views
	require.Len(t, views, 2)
	require.Equal(t, conditions, views[0].Filter)
	require.Equal(t, 400, f.do("POST", viewsPath, "", gin.H{"query": "customer body", "visibility": "team", "filter": conditions}).Code)
	conditions.Intent = "email@buyer.example"
	save("personal", 400)
	conditions.Intent = "shipping"
	f.actor.User = "agent-two"
	member := &f.document.Bindings[0].Members[0]
	member.UserID = f.actor.User
	member.Manage = false
	f.save(t)
	views = fetchQueue(t, f).Views
	require.Len(t, views, 1)
	require.Equal(t, shared, views[0].ID)
	require.False(t, views[0].Removable)
	save("team", 403)
	save("personal", 200)
	require.Equal(t, 404, f.do("POST", viewsPath+"/"+own+"/delete", "", gin.H{}).Code)
	require.Equal(t, 404, f.do("POST", viewsPath+"/"+shared+"/delete", "", gin.H{}).Code)
	member.Manage = true
	f.save(t)
	require.Equal(t, 200, f.do("POST", viewsPath+"/"+shared+"/delete", "", gin.H{}).Code)
	f.document.Bindings[0].Amazon.SellerID = "DEMO_MOVED"
	f.save(t)
	require.Empty(t, fetchQueue(t, f).Views)
	f.actor.Writer = false
	save("personal", 403)
	require.Zero(t, f.writes.Load())
}
func TestPlaybookPreviewAtomicCommitAndExistingEvidence(t *testing.T) {
	f := queueFixture(t)
	v := int64(0)
	req := playbookRequest{Revision: f.rev(t), Recipe: "exchange", Version: &v}
	execute := func(code int) playbookResult {
		w := f.do("POST", conv+"/playbook", "", req)
		require.Equal(t, code, w.Code, w.Body.String())
		if code != 200 {
			return playbookResult{}
		}
		var r struct{ Data playbookResult }
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &r))
		return r.Data
	}
	preview := execute(200)
	require.True(t, preview.AddsTopic)
	require.Len(t, preview.Add, 4)
	require.Zero(t, readCase(t, f).Version)
	req.Apply = true
	result := execute(200)
	require.True(t, result.Applied)
	require.Equal(t, int64(5), result.Hint.Version)
	require.Len(t, result.Hint.Pending, 4)
	execute(409)
	v = 5
	execute(409)
	editCase(t, f, v, "done", "delivery")
	editCase(t, f, v+1, "clear", "packaging")
	v = 7
	req.Apply = false
	again := execute(200)
	require.Empty(t, again.Add)
	require.Contains(t, again.Keep, "delivery")
	require.Equal(t, []string{"packaging"}, again.Skipped)
	require.False(t, again.AddsTopic)
	req.Recipe = "product"
	require.True(t, execute(200).Conflict)
	req.Apply = true
	execute(409)
	require.Equal(t, int64(7), readCase(t, f).Version)
	row := fetchQueue(t, f).Conversations[0]
	require.Equal(t, "exchange", row.Triage.Topic)
	require.Equal(t, v, row.Triage.Version)
	require.True(t, row.Triage.Review, "the list shows another incoming id; don't treat the old check as current")
	req.Recipe = "unknown"
	execute(400)
	req.Recipe = "shipping"
	req.Revision = strings.Repeat("0", 64)
	execute(409)
	f.actor.Writer = false
	execute(403)
	require.Zero(t, f.writes.Load())
}
func TestPlaybookFailureRollsBackAllSlots(t *testing.T) {
	f := setup(t)
	require.NoError(t, f.db.Exec(`CREATE TRIGGER stop_checks BEFORE INSERT ON support_case_anchors WHEN NEW.slot='packaging' BEGIN SELECT RAISE(ABORT,'test'); END;`).Error)
	req := gin.H{"recipe": "exchange", "version": 0, "revision": f.rev(t), "apply": true}
	require.Equal(t, 503, f.do("POST", conv+"/playbook", "", req).Code)
	require.Zero(t, readCase(t, f).Version)
	require.Zero(t, f.writes.Load())
}
func TestPlaybookConcurrentChangesAndInboxRebinding(t *testing.T) {
	f := setup(t)
	req := gin.H{"recipe": "product", "version": 0, "revision": f.rev(t), "apply": true}
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); codes <- f.do("POST", conv+"/playbook", "", req).Code }()
	}
	wg.Wait()
	require.ElementsMatch(t, []int{200, 409}, []int{<-codes, <-codes})
	m := readCase(t, f)
	require.Len(t, m.Tasks, 2)
	require.Equal(t, int64(3), m.Version)
	session := session{grant: f.document.grants(f.actor)[0]}
	chats := []Chat{{ID: 7, LastIncoming: 5}, {ID: 42, LastIncoming: 5}}
	session.enrichQueue(f.db, chats)
	require.Equal(t, m.Version, chats[0].Triage.Version)
	require.Empty(t, chats[1].Triage.Pending)
	session.grant.InboxID = 91
	session.enrichQueue(f.db, chats)
	require.Empty(t, chats[0].Triage.Pending)
	require.Zero(t, f.writes.Load())
}
func TestPlaybookDoesNotDisqualifyPinnedSource(t *testing.T) {
	f := setup(t)
	withKB(f)
	require.Equal(t, 200, f.do("POST", conv+"/memory", "", sourceCommand(t, f, 0, "a")).Code)
	req := gin.H{"recipe": "product", "version": 1, "revision": f.rev(t), "apply": true}
	require.Equal(t, 200, f.do("POST", conv+"/playbook", "", req).Code)
	m := readCase(t, f)
	require.Empty(t, m.Topic)
	require.Equal(t, "current", m.Evidence[0].State)
}
func TestViewsMigrationRoundTrip(t *testing.T) {
	f := setup(t)
	for _, op := range []string{"down", "up"} {
		sql, err := os.ReadFile("../../migrations/sqlite/000067_support_queue_views." + op + ".sql")
		require.NoError(t, err)
		require.NoError(t, f.db.Exec(string(sql)).Error)
		require.Equal(t, op == "up", f.db.Migrator().HasTable(&queueView{}))
	}
}

func TestViewCreationNeedsOperationalSeat(t *testing.T) {
	f := queueFixture(t)
	member := &f.document.Bindings[0].Members[0]
	member.AmazonReview = false
	member.Manage = false
	f.save(t)
	r := f.do("POST", viewsPath, "", gin.H{"visibility": "personal", "filter": queueFilter{"returns", "mine", "late", "pending", "deadline"}})
	require.Equal(t, 403, r.Code)
	require.Empty(t, fetchQueue(t, f).Views)
}

func TestQueueViewQuotaRemainsBoundedDuringConcurrentSaves(t *testing.T) {
	f := queueFixture(t)
	var filters []queueFilter
	for _, intent := range []string{"returns", "shipping", "product", "order", "invoice"} {
		for _, owner := range []string{"any", "mine", "unassigned"} {
			filters = append(filters, queueFilter{intent, owner, "any", "any", "deadline"})
		}
	}
	var wg sync.WaitGroup
	codes := make(chan int, len(filters))
	for _, filter := range filters {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp := f.do("POST", viewsPath, "", gin.H{"filter": filter, "visibility": "personal"})
			if resp.Code == 409 && !strings.Contains(resp.Body.String(), "VIEW_LIMIT") {
				codes <- -1
				return
			}
			codes <- resp.Code
		}()
	}
	wg.Wait()
	close(codes)
	counts := map[int]int{}
	for code := range codes {
		counts[code]++
	}
	require.Equal(t, map[int]int{200: 12, 409: 3}, counts)
	require.Len(t, fetchQueue(t, f).Views, 12)
	// Shared views use a separate quota, even for the same operator.
	require.Equal(t, 200, f.do("POST", viewsPath, "", gin.H{"filter": filters[0], "visibility": "team"}).Code)
	require.Len(t, fetchQueue(t, f).Views, 13)
	require.Zero(t, f.writes.Load())
}
