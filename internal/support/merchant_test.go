package support

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/amazon"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

const connections = "/api/v1/support/amazon/connections"
const connect = connections + "/main/"
const completion = "/api/v1/support/amazon/oauth/complete"
const shopOrigin = "https://desk.example.org"
const appName = "amzn1.sellerapps.app.authorized-example"

type oauthTransport func(*http.Request) (*http.Response, error)

func (f oauthTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type sellerLab struct {
	*fixture
	calls   atomic.Int64
	revoked atomic.Bool
}

func newSellerLab(t *testing.T) *sellerLab {
	t.Helper()
	f := setup(t)
	demoBinding(t, f)
	store := f.document.Bindings[0].Amazon
	store.Authorizer = "merchant"
	store.Mode = amazon.ModeOAuth
	store.SellerID = "SELLER_EXAMPLE"
	f.document.Bindings[0].Members[0].DisplayName = "Test agent"
	f.save(t)
	f.handler = demoHistory(demoID, store.Mailbox, "Channel::Email")
	path := filepath.Join(filepath.Dir(f.config), "app.json")
	cfg, _ := json.Marshal(gin.H{"application_id": appName, "public_origin": shopOrigin, "client_id": "test-app-client", "client_secret": "fixture-not-a-client-secret", "draft": true})
	require.NoError(t, os.WriteFile(path, cfg, 0600))
	t.Setenv("ISLE_AMAZON_OAUTH_CONFIG", path)
	t.Setenv("ISLE_AMAZON_GRANT_KEY", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{83}, 32)))
	RegisterAmazonReturns(f.router)
	f.actor.User = "merchant"
	lab := &sellerLab{fixture: f}
	f.api.orders = amazon.NewWithTransport(oauthTransport(func(r *http.Request) (*http.Response, error) {
		lab.calls.Add(1)
		ok := func(code int, body string) (*http.Response, error) {
			return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
		}
		switch r.URL.Host + r.URL.Path {
		case "api.amazon.com/auth/o2/token":
			if lab.revoked.Load() {
				return ok(400, `{"error":"invalid_grant"}`)
			}
			return ok(200, `{"access_token":"short-fixture-value","refresh_token":"long-fixture-value","expires_in":3600}`)
		case "sellingpartnerapi-na.amazon.com/sellers/v1/marketplaceParticipations":
			return ok(200, `{"payload":[{"marketplace":{"id":"ATVPDKIKX0DER","defaultCurrencyCode":"USD","defaultLanguageCode":"en_US"},"storeName":"Trail fixtures","participation":{"isParticipating":true,"hasSuspendedListings":false}}]}`)
		case "sellingpartnerapi-na.amazon.com/orders/2026-01-01/orders/" + demoID:
			return ok(200, `{"order":{"orderId":"000-0000000-0001001","salesChannel":{"channelName":"AMAZON","marketplaceId":"ATVPDKIKX0DER"},"fulfillment":{"fulfillmentStatus":"SHIPPED","fulfilledBy":"MERCHANT"},"orderItems":[]}}`)
		}
		return ok(500, "unexpected")
	}))
	return lab
}
func (f *sellerLab) fetch(method, path string, body any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	data, _ := json.Marshal(body)
	req := httptest.NewRequest(method, shopOrigin+path, bytes.NewReader(data))
	req.Header.Set("Origin", shopOrigin)
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, req)
	return w
}
func expectMerchant(t *testing.T, w *httptest.ResponseRecorder, code int) {
	t.Helper()
	require.Equal(t, code, w.Code, w.Body.String())
	require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
	require.Equal(t, "no-referrer", w.Header().Get("Referrer-Policy"))
	for _, value := range []string{"long-fixture-value", "short-fixture-value", "fixture-not-a-client-secret", "SELLER_EXAMPLE", "test-app-client", "support@example.org", "private-authorization-code"} {
		require.NotContains(t, w.Body.String(), value)
	}
}
func findCookie(t *testing.T, w *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == name {
			require.True(t, c.Secure && c.HttpOnly && c.SameSite == http.SameSiteLaxMode && c.Path == "/" && c.Domain == "")
			require.NotContains(t, c.Value, "private-authorization-code")
			return c
		}
	}
	t.Fatal("missing flow cookie")
	return nil
}
func responseNext(t *testing.T, w *httptest.ResponseRecorder) *url.URL {
	var out struct {
		Data struct {
			Next string `json:"next_url"`
		}
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
	next, e := url.Parse(out.Data.Next)
	require.NoError(t, e)
	require.Equal(t, "https", next.Scheme)
	return next
}
func (f *sellerLab) start(t *testing.T) (*http.Cookie, string) {
	t.Helper()
	w := f.fetch("POST", connect+"start", gin.H{"version": noGrant})
	expectMerchant(t, w, 200)
	next := responseNext(t, w)
	require.Equal(t, "sellercentral.amazon.com", next.Host)
	require.Equal(t, "beta", next.Query().Get("version"))
	return findCookie(t, w, merchantBrowser), next.Query().Get("state")
}
func (f *sellerLab) exchangeCookie(t *testing.T, browser *http.Cookie, state, seller string) *http.Cookie {
	t.Helper()
	params := url.Values{"selling_partner_id": {seller}, "spapi_oauth_code": {"private-authorization-code"}, "state": {state}}
	w := f.fetch("GET", amazon.CallbackPath+"?"+params.Encode(), nil, browser)
	expectMerchant(t, w, 303)
	require.Equal(t, merchantPage+"/return", w.Header().Get("Location"))
	return findCookie(t, w, merchantTicket)
}
func (f *sellerLab) complete(t *testing.T) merchantView {
	t.Helper()
	browser, state := f.start(t)
	ticket := f.exchangeCookie(t, browser, state, "SELLER_EXAMPLE")
	w := f.fetch("POST", completion, gin.H{}, browser, ticket)
	expectMerchant(t, w, 200)
	var response struct {
		Data struct {
			Connection merchantView `json:"connection"`
		}
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
	return response.Data.Connection
}
func (f *sellerLab) list(t *testing.T) []merchantView {
	w := f.fetch("GET", connections, nil)
	expectMerchant(t, w, 200)
	var output struct{ Data []merchantView }
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &output))
	return output.Data
}

func TestMerchantConsentIsNotAgentAccess(t *testing.T) {
	f := newSellerLab(t)
	require.Equal(t, merchantGone, f.list(t)[0].State)
	v := f.complete(t)
	require.Equal(t, merchantReady, v.State)
	require.Equal(t, "Trail fixtures", v.Profile.StoreName)
	require.Equal(t, "outdoor@shops.example", v.NotificationAddress)
	require.False(t, v.CanCheckMail)
	require.Equal(t, "USD", v.Profile.Currency)
	require.Len(t, v.Seats, 1)
	require.False(t, v.Seats[0].Active)
	require.Equal(t, "Test agent", v.Seats[0].Label)
	require.NotNil(t, v.RenewAt)
	row, err := loadMerchant(f.db, f.document.Bindings[0])
	require.NoError(t, err)
	require.NotEmpty(t, row.Sealed)
	require.NotContains(t, row.Sealed, "long-fixture-value")
	require.NotContains(t, row.Sealed, "Trail fixtures")
	require.Equal(t, 404, f.get(conv).Code, "merchant is not an agent")
	f.actor.User = "tester"
	require.Empty(t, f.list(t))
	require.Equal(t, 404, f.get(conv).Code)
	require.Equal(t, 404, f.fetch("POST", connect+"seats", gin.H{"version": v.Version, "seats": []string{v.Seats[0].Key}}).Code)
	f.actor.User = "merchant"
	require.Equal(t, 400, f.fetch("POST", connect+"seats", gin.H{"version": v.Version, "seats": []string{"unlisted"}}).Code)
	require.Equal(t, 400, f.fetch("POST", connect+"seats", gin.H{"version": v.Version, "seats": []string{v.Seats[0].Key, v.Seats[0].Key}}).Code)
	selectAgent := gin.H{"version": v.Version, "seats": []string{v.Seats[0].Key}}
	expectMerchant(t, f.fetch("POST", connect+"seats", selectAgent), 200)
	require.Equal(t, 409, f.fetch("POST", connect+"seats", selectAgent).Code)
	f.actor.User = "tester"
	revision := f.rev(t)
	order := f.do("POST", conv+"/amazon/order", "", gin.H{"revision": revision})
	require.Equal(t, 200, order.Code, order.Body.String())
	require.Contains(t, order.Body.String(), `"number_suffix":"1001"`)
	require.NotContains(t, order.Body.String(), demoID)
	require.NotContains(t, f.get("/api/v1/support/bindings").Body.String(), "Trail fixtures")
	f.actor.User = "merchant"
	v = f.list(t)[0]
	require.Equal(t, merchantActive, v.State)
	require.True(t, v.Seats[0].Active)
	expectMerchant(t, f.fetch("POST", connect+"seats", gin.H{"version": v.Version, "seats": []string{}}), 200)
	f.actor.User = "tester"
	require.Equal(t, 404, f.get(conv+"/messages").Code)
	require.Equal(t, 404, f.get(conv+"/memory").Code)
	require.Equal(t, 404, f.do("POST", conv+"/amazon/order", "", gin.H{"revision": revision}).Code)
	f.actor.User = "merchant"
	v = f.list(t)[0]
	require.Equal(t, merchantPaused, v.State)
	expectMerchant(t, f.fetch("POST", connect+"disconnect", gin.H{"version": v.Version}), 200)
	v = f.list(t)[0]
	require.Equal(t, merchantGone, v.State)
	require.Nil(t, v.Profile)
	require.Equal(t, "disconnect", v.Events[0].Action)
	row, err = loadMerchant(f.db, f.document.Bindings[0])
	require.NoError(t, err)
	require.Empty(t, row.Sealed)
	require.Empty(t, row.keys())
	require.Zero(t, f.writes.Load())
}

func TestWebsiteLoginIntermediateAndSingleUse(t *testing.T) {
	f := newSellerLab(t)
	browser, state := f.start(t)
	callback := "https://amazon.com/apps/authorize/confirm/" + appName
	fields := url.Values{"selling_partner_id": {"SELLER_EXAMPLE"}, "amazon_callback_uri": {callback}, "amazon_state": {"amazon-sample-state"}, "version": {"beta"}}
	w := f.fetch("GET", amazon.LoginPath+"?"+fields.Encode(), nil, browser)
	expectMerchant(t, w, 303)
	ticket := findCookie(t, w, merchantTicket)
	follow := f.fetch("POST", completion, gin.H{}, browser, ticket)
	expectMerchant(t, follow, 200)
	next := responseNext(t, follow)
	require.Equal(t, "amazon.com", next.Host)
	require.Equal(t, shopOrigin+amazon.CallbackPath, next.Query().Get("redirect_uri"))
	nextState := next.Query().Get("state")
	require.NotEqual(t, state, nextState)
	require.Equal(t, 409, f.fetch("POST", completion, gin.H{}, browser, ticket).Code)
	old := f.exchangeCookie(t, browser, state, "SELLER_EXAMPLE")
	require.Equal(t, 409, f.fetch("POST", completion, gin.H{}, browser, old).Code)
	require.Zero(t, f.calls.Load())
	final := f.exchangeCookie(t, browser, nextState, "SELLER_EXAMPLE")
	var wg sync.WaitGroup
	statuses := make(chan int, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); statuses <- f.fetch("POST", completion, gin.H{}, browser, final).Code }()
	}
	wg.Wait()
	require.ElementsMatch(t, []int{200, 409}, []int{<-statuses, <-statuses})
	require.Equal(t, int64(2), f.calls.Load())
}

func TestMerchantRejectsMismatchesExpiredAndCancelledReturns(t *testing.T) {
	f := newSellerLab(t)
	browser, state := f.start(t)
	ticket := f.exchangeCookie(t, browser, state, "SELLER_EXAMPLE")
	foreign := f.exchangeCookie(t, browser, state, "WRONG_SELLER")
	require.Equal(t, 403, f.fetch("POST", completion, gin.H{}, browser, foreign).Code)
	require.Equal(t, 409, f.fetch("POST", completion, gin.H{}, ticket).Code)
	require.Equal(t, 409, f.fetch("POST", completion, gin.H{}, browser, f.exchangeCookie(t, browser, "wrong", "SELLER_EXAMPLE")).Code)
	f.actor.User = "tester"
	require.Equal(t, 409, f.fetch("POST", completion, gin.H{}, browser, ticket).Code)
	f.actor.User = "merchant"
	f.actor.Tenant = 2
	require.Equal(t, 409, f.fetch("POST", completion, gin.H{}, browser, ticket).Code)
	f.actor.Tenant = 1
	f.actor.Writer = false
	require.Equal(t, 404, f.fetch("POST", completion, gin.H{}, browser, ticket).Code)
	f.actor.Writer = true
	require.NoError(t, f.db.Model(&merchantFlow{}).Where("phase = ?", "consent").Update("expires_at", time.Now().Add(-time.Minute)).Error)
	require.Equal(t, 409, f.fetch("POST", completion, gin.H{}, browser, ticket).Code)
	browser, state = f.start(t)
	ticket = f.exchangeCookie(t, browser, state, "SELLER_EXAMPLE")
	expectMerchant(t, f.fetch("POST", connect+"disconnect", gin.H{"version": noGrant}), 200)
	require.Equal(t, 409, f.fetch("POST", completion, gin.H{}, browser, ticket).Code)
	require.Zero(t, f.calls.Load())
	require.Equal(t, 403, f.do("POST", connect+"start", "", gin.H{"version": f.list(t)[0].Version}).Code)
}

func TestMerchantRevocationRotatedScopesAndNoPasswordEndpoint(t *testing.T) {
	f := newSellerLab(t)
	v := f.complete(t)
	expectMerchant(t, f.fetch("POST", connect+"seats", gin.H{"version": v.Version, "seats": []string{v.Seats[0].Key}}), 200)
	f.actor.User = "tester"
	require.Equal(t, 200, f.get(conv).Code)
	f.document.Bindings[0].KnowledgeBases = []string{"new-kb"}
	f.save(t)
	require.Equal(t, 404, f.get(conv).Code)
	f.actor.User = "merchant"
	v = f.list(t)[0]
	require.False(t, v.Seats[0].Active)
	require.Equal(t, 400, f.fetch("POST", connect+"start", gin.H{"version": v.Version, "password": "not-accepted"}).Code)
	require.NoError(t, f.db.Model(&merchantGrant{}).Where("version = ?", v.Version).Update("checked_at", time.Now().Add(-time.Hour)).Error)
	f.revoked.Store(true)
	require.Equal(t, 409, f.fetch("POST", connect+"check", gin.H{"version": v.Version}).Code)
	v = f.list(t)[0]
	require.Equal(t, merchantExpired, v.State)
	require.Nil(t, v.Profile)
	require.False(t, v.Seats[0].Active)
	require.Zero(t, f.writes.Load())
}
func TestMerchantDemoNeverContactsAmazon(t *testing.T) {
	f := newSellerLab(t)
	store := f.document.Bindings[0].Amazon
	store.SellerID = "DEMO_TRAIL"
	store.Mode = amazon.ModeDemo
	f.save(t)
	v := f.list(t)[0]
	for range 2 {
		expectMerchant(t, f.fetch("POST", connect+"start", gin.H{"version": v.Version}), 200)
		v = f.list(t)[0]
		require.Equal(t, merchantReady, v.State)
		require.Equal(t, "demo", v.Mode)
		expectMerchant(t, f.fetch("POST", connect+"disconnect", gin.H{"version": v.Version}), 200)
		v = f.list(t)[0]
	}
	require.Zero(t, f.calls.Load())
}
func TestMerchantMigrationRoundTrip(t *testing.T) {
	f := setup(t)
	for _, step := range []string{"down", "up"} {
		raw, err := os.ReadFile("../../migrations/sqlite/000066_support_merchant_grants." + step + ".sql")
		require.NoError(t, err)
		require.NoError(t, f.db.Exec(string(raw)).Error)
		for _, v := range []any{&merchantGrant{}, &merchantEvent{}, &merchantFlow{}} {
			require.Equal(t, step == "up", f.db.Migrator().HasTable(v))
		}
	}
}
