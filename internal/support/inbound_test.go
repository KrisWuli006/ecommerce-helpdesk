package support

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestInboundDiagnosticsRequireBoundPublicEmail(t *testing.T) {
	f := setup(t)
	endpoint := "/api/v1/support/bindings/main/amazon/inbound"
	require.Equal(t, 403, f.do("POST", endpoint, "", gin.H{}).Code)
	demoBinding(t, f)
	full := demoHistory("Reachable", "outdoor@shops.example", "Channel::Email")
	const marker = "ISLE-CHECK-1234567890ABCDEF"
	var stamp atomic.Int64
	stamp.Store(time.Now().Unix())
	f.handler = func(w http.ResponseWriter, r *http.Request) bool {
		switch {
		case strings.HasSuffix(r.URL.Path, "/inboxes"):
			fmt.Fprint(w, `{"payload":[{"id":22,"channel_type":"Channel::Email","email":"outdoor@shops.example","imap_enabled":true,"forwarding_enabled":true,"smtp_password":"should-never-appear","imap_password":"demo-not-shared","reauthorization_required":true}]}`)
		case strings.HasSuffix(r.URL.Path, "/conversations"):
			fmt.Fprint(w, `{"data":{"payload":[`+strings.Replace(exampleChat, "WebWidget", "Email", 1)+`]}}`)
		case strings.HasSuffix(r.URL.Path, "/messages"):
			now := stamp.Load()
			fmt.Fprintf(w, `{"payload":[{"id":41,"content":"%s","inbox_id":22,"conversation_id":7,"private":false,"message_type":0,"content_type":"incoming_email","created_at":%d},{"id":42,"content":"private-test-phrase","inbox_id":22,"conversation_id":7,"private":true,"message_type":1,"content_type":"text","created_at":%d},{"id":43,"content":"ISLE-CHECK-0000000000000000","inbox_id":22,"conversation_id":7,"private":false,"message_type":1,"content_type":"text","created_at":%d}]}`, marker, now, now, now)
		default:
			return full(w, r)
		}
		return true
	}
	read := func(marker string) inboundHealth {
		t.Helper()
		result := f.do("POST", endpoint, "", gin.H{"marker": marker})
		require.Equal(t, 200, result.Code, result.Body.String())
		var out struct{ Data inboundHealth }
		require.NoError(t, json.Unmarshal(result.Body.Bytes(), &out))
		for _, s := range []string{"@shops", "should-never", "demo-not-shared", "ISLE-CHECK", "private-test-phrase", "Lee", "content", "messages", "inbox_id"} {
			require.NotContains(t, result.Body.String(), s)
		}
		return out.Data
	}
	report := read(marker)
	require.Equal(t, "seen", report.Probe)
	require.Equal(t, 1, report.Incoming)
	require.Equal(t, 1, report.Sampled)
	require.True(t, report.Demo)
	require.True(t, *report.IMAP)
	require.True(t, report.NeedsRenewal)
	require.Equal(t, "not_seen", read("ISLE-CHECK-0000000000000000").Probe)
	stamp.Add(-16 * 60)
	require.Equal(t, "not_seen", read(marker).Probe)
	require.Equal(t, 400, f.do("POST", endpoint, "", gin.H{"marker": "buyer supplied words"}).Code)
	require.Equal(t, 400, f.do("POST", endpoint, "", gin.H{"mailbox": "any@example.org"}).Code)
	require.Equal(t, 400, f.do("POST", endpoint+"?market=UK", "", gin.H{}).Code)
	f.actor.Writer = false
	require.Equal(t, 403, f.do("POST", endpoint, "", gin.H{}).Code)
	f.actor.Tenant = 12
	require.Equal(t, 404, f.do("POST", endpoint, "", gin.H{}).Code)
	require.Zero(t, f.writes.Load())
}
