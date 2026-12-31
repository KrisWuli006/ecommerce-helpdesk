package support

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func referenceFor(t *testing.T, f *fixture, id int64, version int64, slot, state string, source Article) caseAnchor {
	t.Helper()
	session := session{grant: f.document.grants(f.actor)[0]}
	row := caseAnchor{Scope: session.caseScope(id), TenantID: 1, BindingID: "main", ActorID: "other-operator", ConversationID: id,
		Slot: slot, Seq: version, State: state, ChunkID: source.ChunkID, Digest: articleDigest(&source), CreatedAt: time.Now().UTC()}
	require.NoError(t, f.db.Create(&row).Error)
	return row
}
func TestPolicyBacklinksAreScopedAndDoNotReuseCustomerData(t *testing.T) {
	f := setup(t)
	k := withKB(f)
	pin := sourceCommand(t, f, 0, "a")
	require.Equal(t, 200, f.do("POST", conv+"/memory", "", pin).Code)
	for _, id := range []int64{23, 24, 25, 26, 27, 28} {
		referenceFor(t, f, id, 1, "source:1", "pinned", k.refs["a"])
	}
	referenceFor(t, f, 24, 2, "source:1", "clear", Article{})
	referenceFor(t, f, 25, 2, "topic", "shipping", Article{})
	referenceFor(t, f, 29, 1, "source:3", "pinned", k.refs["b"])
	// Binding slug and chunk ID reused on a different channel and seller.
	row := referenceFor(t, f, 30, 1, "source:1", "pinned", k.refs["a"])
	require.NoError(t, f.db.Model(&row).Update("scope", "stale-binding").Error)
	var unexpected atomic.Bool
	f.handler = func(w http.ResponseWriter, r *http.Request) bool {
		if !strings.Contains(r.URL.Path, "/conversations/") || strings.HasSuffix(r.URL.Path, "/7") {
			return false
		}
		num := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		body := strings.ReplaceAll(exampleChat, `"id":7,`, `"id":`+num+",")
		switch num {
		case "23":
			body = strings.Replace(body, `"status":"open"`, `"status":"resolved"`, 1)
		case "26":
			body = strings.Replace(body, `"assignee":{"id":5`, `"assignee":{"id":100`, 1)
		case "27":
			w.WriteHeader(404)
			return true
		case "28":
			body = strings.Replace(body, `"inbox_id":22`, `"inbox_id":33`, 1)
		default:
			unexpected.Store(true)
			w.WriteHeader(404)
			return true
		}
		fmt.Fprint(w, body)
		return true
	}
	lookup := func() []policyLink {
		w := f.do("POST", conv+"/memory/policy-cases", "", gin.H{"slot": "source:1", "revision": pin.Revision, "version": 1})
		require.Equal(t, 200, w.Code, w.Body.String())
		var result struct{ Data []policyLink }
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
		for _, term := range []string{"secret@", "Lee", "PRIVATE", "other-operator", "title", "digest", "other shop", "buyer", "chunk_id", "agent_id"} {
			require.NotContains(t, w.Body.String(), term)
		}
		return result.Data
	}
	links := lookup()
	require.Len(t, links, 1)
	require.Equal(t, int64(23), links[0].ConversationID)
	require.Equal(t, "current", links[0].State)
	require.Equal(t, "resolved", links[0].Status)
	require.False(t, unexpected.Load())
	revised := k.refs["a"]
	revised.Content = "changed conditions"
	k.refs["a"] = revised
	require.Equal(t, "changed", lookup()[0].State)
	delete(k.refs, "a")
	req := gin.H{"slot": "source:1", "revision": pin.Revision, "version": 1}
	require.Equal(t, 404, f.do("POST", conv+"/memory/policy-cases", "", req).Code)
	f.actor.Writer = false
	require.Equal(t, 403, f.do("POST", conv+"/memory/policy-cases", "", req).Code)
	require.Zero(t, f.writes.Load())
}
func TestPolicyBacklinksRejectArbitraryRequestsAndUnpinnedVersions(t *testing.T) {
	f := setup(t)
	withKB(f)
	pin := sourceCommand(t, f, 0, "a")
	require.Equal(t, 200, f.do("POST", conv+"/memory", "", pin).Code)
	run := func(req gin.H) int { return f.do("POST", conv+"/memory/policy-cases", "", req).Code }
	require.Equal(t, 400, run(gin.H{"slot": "source:1", "revision": pin.Revision, "version": 1, "chunk_id": "b"}))
	require.Equal(t, 400, run(gin.H{"slot": "a", "revision": pin.Revision, "version": 1}))
	require.Equal(t, 409, run(gin.H{"slot": "source:1", "revision": pin.Revision, "version": 9}))
	require.Equal(t, 404, run(gin.H{"slot": "source:2", "revision": pin.Revision, "version": 1}))
	editCase(t, f, 1, "unpin", "source:1")
	require.Equal(t, 404, run(gin.H{"slot": "source:1", "revision": pin.Revision, "version": 2}))
}
func TestPolicyBacklinksBoundedAndResistConcurrentRemoval(t *testing.T) {
	f := setup(t)
	k := withKB(f)
	pin := sourceCommand(t, f, 0, "a")
	require.Equal(t, 200, f.do("POST", conv+"/memory", "", pin).Code)
	for id := int64(51); id <= 65; id++ {
		referenceFor(t, f, id, 1, "source:1", "pinned", k.refs["a"])
	}
	var calls atomic.Int64
	f.handler = func(w http.ResponseWriter, r *http.Request) bool {
		if !strings.Contains(r.URL.Path, "/conversations/") || strings.HasSuffix(r.URL.Path, "/7") {
			return false
		}
		calls.Add(1)
		num := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		id, _ := strconv.ParseInt(num, 10, 64)
		removed := caseAnchor{TenantID: 1, BindingID: "main", ActorID: "other", ConversationID: id, Seq: 2, Slot: "source:1", State: "clear", CreatedAt: time.Now().UTC()}
		s := session{grant: f.document.grants(f.actor)[0]}
		removed.Scope = s.caseScope(id)
		if err := f.db.Create(&removed).Error; err != nil {
			http.Error(w, "test setup", 500)
			return true
		}
		fmt.Fprint(w, strings.ReplaceAll(exampleChat, `"id":7,`, `"id":`+num+","))
		return true
	}
	w := f.do("POST", conv+"/memory/policy-cases", "", gin.H{"slot": "source:1", "version": 1, "revision": pin.Revision})
	require.Equal(t, 200, w.Code, w.Body.String())
	require.JSONEq(t, `{"success":true,"data":[]}`, w.Body.String())
	require.Equal(t, int64(8), calls.Load())
}
