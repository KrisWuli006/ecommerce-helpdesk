package support

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/amazon"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

const demoID = "000-0000000-0001001"

func demoBinding(t *testing.T, f *fixture) {
	t.Helper()
	b := &f.document.Bindings[0]
	b.Amazon = &amazon.Store{SellerID: "DEMO_TRAIL", Mode: "demo", MarketplaceID: "ATVPDKIKX0DER", Mailbox: "outdoor@shops.example"}
	b.Members[0].Reply = false
	b.Members[0].AmazonReview = true
	f.save(t)
}
func demoHistory(content, mailbox, channel string) func(http.ResponseWriter, *http.Request) bool {
	return func(w http.ResponseWriter, r *http.Request) bool {
		switch {
		case strings.HasSuffix(r.URL.Path, "/inboxes"):
			fmt.Fprintf(w, `{"payload":[{"id":22,"channel_type":"%s","email":"%s"}]}`, channel, mailbox)
		case strings.HasSuffix(r.URL.Path, "/7"):
			fmt.Fprint(w, strings.Replace(exampleChat, "Channel::WebWidget", "Channel::Email", 1))
		case strings.HasSuffix(r.URL.Path, "/messages"):
			msg := map[string]any{"id": 11, "inbox_id": 22, "conversation_id": 7, "message_type": 0, "private": false, "content_type": "incoming_email", "content": content, "sender": map[string]string{"name": "customer@example.com"}}
			private := map[string]any{"id": 12, "inbox_id": 22, "conversation_id": 7, "message_type": 0, "private": true, "content_type": "text", "content": "000-0000000-0009999"}
			outgoing := map[string]any{"id": 13, "inbox_id": 22, "conversation_id": 7, "message_type": 1, "private": false, "content_type": "text", "content": "000-0000000-0003003"}
			_ = json.NewEncoder(w).Encode(map[string]any{"payload": []any{msg, private, outgoing}})
		default:
			return false
		}
		return true
	}
}
func TestAmazonContextComesOnlyFromVisibleIncomingMail(t *testing.T) {
	f := setup(t)
	demoBinding(t, f)
	f.handler = demoHistory("Order "+demoID+" buyer@mail.example", "outdoor@shops.example", "Channel::Email")
	w := f.get("/api/v1/support/bindings")
	require.Contains(t, w.Body.String(), `"site":"US"`)
	require.Contains(t, w.Body.String(), `"reply":false`)
	require.NotContains(t, w.Body.String(), "DEMO_TRAIL")
	require.NotContains(t, w.Body.String(), "shops.example")
	h := f.get(conv + "/messages")
	require.Equal(t, 200, h.Code)
	for _, private := range []string{demoID, "buyer@mail", "customer@example", "0009999", "0003003"} {
		require.NotContains(t, h.Body.String(), private)
	}
	require.Contains(t, h.Body.String(), `"can_draft":true`)
	require.Contains(t, h.Body.String(), `"can_reply":false`)
	rev := f.rev(t)
	request := map[string]string{"revision": rev}
	q := f.do("POST", conv+"/amazon/order", "", request)
	require.Equal(t, 200, q.Code, q.Body.String())
	require.Contains(t, q.Body.String(), `"number_suffix":"1001"`)
	require.Contains(t, q.Body.String(), `"mode":"demo"`)
	require.NotContains(t, q.Body.String(), demoID)
	require.Equal(t, 400, f.do("POST", conv+"/amazon/order", "", map[string]string{"order_id": demoID, "revision": rev}).Code)
	require.Equal(t, 400, f.do("POST", conv+"/amazon/order?site=DE", "", request).Code)
	require.Equal(t, 409, f.do("POST", conv+"/amazon/order", "", map[string]string{"revision": strings.Repeat("0", 64)}).Code)
	require.Equal(t, 403, f.do("POST", conv+"/replies", uuid.NewString(), command{Revision: rev, Text: "must not send"}).Code)
	require.Equal(t, 200, f.get(conv+"/snippets").Code)
	f.actor.Writer = false
	require.Equal(t, 403, f.do("POST", conv+"/amazon/order", "", request).Code)
	require.Equal(t, 403, f.get(conv+"/snippets").Code)
	require.Contains(t, f.get(conv+"/messages").Body.String(), `"can_draft":false`)
	require.Zero(t, f.writes.Load())
}
func TestAmazonNoGuessOnAmbiguityOrDisabledLookup(t *testing.T) {
	f := setup(t)
	demoBinding(t, f)
	for _, tc := range []struct {
		body string
		code int
		tag  string
	}{
		{"no order", 422, "AMAZON_NO_ORDER"},
		{demoID + " or 000-0000000-0002002", 409, "AMAZON_MULTIPLE_ORDERS"},
		{"000-0000000-0002002", 422, "AMAZON_ORDER_NOT_VERIFIED"},
	} {
		f.handler = demoHistory(tc.body, "outdoor@shops.example", "Channel::Email")
		w := f.do("POST", conv+"/amazon/order", "", map[string]string{"revision": f.rev(t)})
		require.Equal(t, tc.code, w.Code)
		require.Contains(t, w.Body.String(), tc.tag)
	}
	f.document.Bindings[0].Amazon.Mode = amazon.ModeInbox
	f.save(t)
	require.Contains(t, f.do("POST", conv+"/amazon/order", "", map[string]string{"revision": f.rev(t)}).Body.String(), "AMAZON_INBOX_ONLY")
	f.actor.Tenant = 98
	require.Equal(t, 404, f.get(conv).Code)
	require.Zero(t, f.writes.Load())
}
func TestAmazonStoreChannelAndMailboxMustMatch(t *testing.T) {
	f := setup(t)
	demoBinding(t, f)
	f.handler = demoHistory(demoID, "outdoor@shops.example", "Channel::WebWidget")
	require.Equal(t, 404, f.get(conv).Code)
	f.handler = demoHistory(demoID, "wrong@example.com", "Channel::Email")
	require.Equal(t, 404, f.get(conv).Code)
	f.handler = demoHistory(demoID, "outdoor@shops.example", "Channel::Email")
	require.Equal(t, 200, f.get(conv).Code)
	f.handler = demoHistory(demoID, "wrong@example.com", "Channel::Email")
	require.Equal(t, 404, f.get(conv).Code)
	f.document.Bindings[0].Members[0].Reply = true
	f.save(t)
	_, err := loadConfig(f.config)
	require.Error(t, err)
}
func TestAmazonBindingUniqueness(t *testing.T) {
	f := setup(t)
	demoBinding(t, f)
	first := f.document.Bindings[0]
	second := first
	second.ID = "other"
	second.InboxID = 28
	other := *first.Amazon
	second.Amazon = &other
	f.document.Bindings = append(f.document.Bindings, second)
	for _, tc := range []struct {
		site, mailbox string
		tenant        uint64
		valid         bool
	}{
		{"ATVPDKIKX0DER", "other@shops.example", 1, false},
		{"A1F83G8C2ARO7P", "outdoor@shops.example", 1, false},
		{"A1F83G8C2ARO7P", "other@shops.example", 2, false},
		{"A1F83G8C2ARO7P", "other@shops.example", 1, true},
	} {
		other.MarketplaceID = tc.site
		other.Mailbox = tc.mailbox
		f.document.Bindings[1].TenantID = tc.tenant
		f.save(t)
		_, err := loadConfig(f.config)
		require.Equal(t, tc.valid, err == nil)
	}
}

func TestAmazonSubjectEvidenceIsNotRendered(t *testing.T) {
	f := setup(t)
	demoBinding(t, f)
	fallback := demoHistory("", "outdoor@shops.example", "Channel::Email")
	f.handler = func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, "/messages") {
			fmt.Fprint(w, `{"payload":[{"id":32,"conversation_id":7,"inbox_id":22,"message_type":0,"private":false,"content_type":"incoming_email","content":"Can I exchange my jacket?","content_attributes":{"email":{"subject":"Order 000-0000000-0001001","html_content":{"full":"private-markup"},"headers":{"from":"sender@private.example"}}}}]}`)
			return true
		}
		return fallback(w, r)
	}
	body := f.get(conv + "/messages").Body.String()
	require.Contains(t, body, "exchange my jacket")
	for _, v := range []string{"private-markup", "sender@private", demoID} {
		require.NotContains(t, body, v)
	}
	w := f.do("POST", conv+"/amazon/order", "", map[string]string{"revision": f.rev(t)})
	require.Equal(t, 200, w.Code)
	require.Contains(t, w.Body.String(), `"number_suffix":"1001"`)
}
