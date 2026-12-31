package amazon

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const testApplication = "amzn1.sellerapps.app.example-application-001"
const demoProfile = `{"payload":[{"marketplace":{"id":"A1F83G8C2ARO7P"},"storeName":"secret other store","participation":{"isParticipating":true}},{"marketplace":{"id":"ATVPDKIKX0DER","defaultCurrencyCode":"USD","defaultLanguageCode":"en_US"},"storeName":"Authorized shop","participation":{"isParticipating":true,"hasSuspendedListings":true},"contact":"hidden@example.org"}]}`
const fakeLWA = `{"refresh_token":"example-refresh-token","access_token":"example-short-life","expires_in":3600}`

func appFixture(t *testing.T) (*App, Store) {
	t.Helper()
	cfg := appConfig{ID: testApplication, Origin: "https://desk.example.org", ClientID: "example-client", Secret: "not-a-live-secret", Draft: true}
	app, err := buildApp(cfg, bytes.Repeat([]byte{123}, 32))
	require.NoError(t, err)
	store := Store{Mode: ModeOAuth, MarketplaceID: us, SellerID: "SAMPLE_SELLER", Authorizer: "merchant", Mailbox: "shop@example.org"}
	require.NoError(t, store.Validate(channel))
	return app, store
}
func TestOfficialConsentRegionsAndLoginContinuation(t *testing.T) {
	app, store := appFixture(t)
	for _, pair := range []struct{ market, host string }{{us, "sellercentral.amazon.com"}, {uk, "sellercentral-europe.amazon.com"}, {jp, "sellercentral.amazon.co.jp"}} {
		store.MarketplaceID = pair.market
		next, e := url.Parse(app.ConsentURL(store, "unique-value"))
		require.NoError(t, e)
		require.Equal(t, pair.host, next.Host)
		require.Equal(t, "/apps/authorize/consent", next.Path)
		require.Equal(t, "unique-value", next.Query().Get("state"))
		require.Equal(t, "beta", next.Query().Get("version"))
		require.Equal(t, testApplication, next.Query().Get("application_id"))
		require.NotContains(t, next.String(), app.config.Secret)
	}
	app.config.Draft = false
	require.NotContains(t, app.ConsentURL(store, "other"), "version=")
	callback := "https://amazon.com/apps/authorize/confirm/" + testApplication
	next, e := app.ContinueURL(store, callback, "opaque:seller-value", "next-state")
	require.NoError(t, e)
	u, e := url.Parse(next)
	require.NoError(t, e)
	require.Equal(t, app.Origin()+CallbackPath, u.Query().Get("redirect_uri"))
	require.Equal(t, "opaque:seller-value", u.Query().Get("amazon_state"))
	for _, bad := range []string{"https://example.org", callback + "-other", callback + "?redirect_uri=elsewhere", callback + "#fragment", strings.Replace(callback, "https", "http", 1)} {
		_, err := app.ContinueURL(store, bad, "amazon-state", "next")
		require.Error(t, err)
	}
}
func TestMerchantResponseBridgeIsConfidentialShortLivedAndBrowserBound(t *testing.T) {
	app, s := appFixture(t)
	now := time.Now()
	fields := url.Values{"selling_partner_id": {s.SellerID}, "state": {"example-state"}, "spapi_oauth_code": {"short-lived-sample-code"}}
	sealed, err := app.PackReturn("same_browser", "callback", fields, now)
	require.NoError(t, err)
	require.NotContains(t, sealed, "sample-code")
	got, err := app.ReadReturn("same_browser", sealed, now.Add(time.Minute))
	require.NoError(t, err)
	require.Equal(t, fields.Get("spapi_oauth_code"), got.Code)
	_, err = app.ReadReturn("other_browser", sealed, now)
	require.Error(t, err)
	_, err = app.ReadReturn("same_browser", sealed, now.Add(4*time.Minute))
	require.Error(t, err)
	fields.Add("state", "duplicate")
	_, err = app.PackReturn("same_browser", "callback", fields, now)
	require.Error(t, err)
}

func TestAuthorizationExchangesForScopedSellerProfileAndOrder(t *testing.T) {
	app, s := appFixture(t)
	client := New()
	calls := []string{}
	client.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		calls = append(calls, r.URL.Host+r.URL.Path)
		require.Empty(t, r.Header.Get("Authorization"))
		require.Equal(t, "https", r.URL.Scheme)
		switch r.URL.Host + r.URL.Path {
		case "api.amazon.com/auth/o2/token":
			require.NoError(t, r.ParseForm())
			require.Equal(t, app.config.ClientID, r.PostForm.Get("client_id"))
			require.Equal(t, app.config.Secret, r.PostForm.Get("client_secret"))
			if r.PostForm.Get("grant_type") == "authorization_code" {
				require.Equal(t, "test-code", r.PostForm.Get("code"))
				require.Equal(t, app.Origin()+CallbackPath, r.PostForm.Get("redirect_uri"))
				return respond(200, fakeLWA)
			}
			require.Equal(t, "refresh_token", r.PostForm.Get("grant_type"))
			require.Equal(t, "example-refresh-token", r.PostForm.Get("refresh_token"))
			return respond(200, tokenResponse)
		case "sellingpartnerapi-na.amazon.com/sellers/v1/marketplaceParticipations":
			require.Equal(t, "GET", r.Method)
			require.NotEmpty(t, r.Header.Get("x-amz-access-token"))
			return respond(200, demoProfile)
		case "sellingpartnerapi-na.amazon.com/orders/2026-01-01/orders/" + exampleID:
			require.Equal(t, "FULFILLMENT", r.URL.Query().Get("includedData"))
			return respond(200, orderJSON)
		}
		t.Fatal("unexpected external request")
		return nil, ErrOffline
	})
	ctx := context.Background()
	grant, info, err := client.Exchange(ctx, app, s, "scope-us", "test-code")
	require.NoError(t, err)
	require.Equal(t, "Authorized shop", info.StoreName)
	require.True(t, info.HasSuspendedListings)
	require.Equal(t, "USD", info.Currency)
	require.Equal(t, "en_US", info.Language)
	require.Len(t, calls, 2)
	projection, _ := json.Marshal(info)
	for _, term := range []string{"secret other", "example-refresh", "example-short-life", "@example.org", s.SellerID, app.config.Secret} {
		require.NotContains(t, string(projection)+grant, term)
	}
	_, err = app.Profile(s, "other-binding", grant)
	require.Error(t, err)
	other := s
	other.SellerID = "OTHER_SELLER"
	_, err = app.Profile(other, "scope-us", grant)
	require.Error(t, err)
	refreshed, err := client.Recheck(ctx, app, 42, s, "scope-us", grant)
	require.NoError(t, err)
	require.NotEqual(t, grant, refreshed)
	var cd Candidate
	cd.Observe(exampleID)
	result, err := client.LookupAuthorized(ctx, app, 42, s, "scope-us", refreshed, cd)
	require.NoError(t, err)
	require.Equal(t, "1001", result.NumberSuffix)
	require.Equal(t, ModeOAuth, result.Mode)
	require.Len(t, calls, 6)
	client.Forget(42, s)
	_, found := client.sessions.Load(sellerKey(42, s))
	require.False(t, found)
}
func TestMerchantUnavailableScopeAndRevokedGrant(t *testing.T) {
	app, s := appFixture(t)
	client := New()
	for _, raw := range []string{`{"payload":[]}`, strings.ReplaceAll(demoProfile, "ATVPDKIKX0DER", "UNKNOWN"), strings.ReplaceAll(demoProfile, `"isParticipating":true`, `"isParticipating":false`)} {
		client.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.Method == "POST" {
				return respond(200, fakeLWA)
			}
			return respond(200, raw)
		})
		sealed, _, err := client.Exchange(context.Background(), app, s, "scope", "sample")
		require.ErrorIs(t, err, ErrNotParticipating)
		require.Empty(t, sealed)
	}
	client.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		return respond(400, `{"error":"invalid_grant","error_description":"do-not-forward"}`)
	})
	_, _, err := client.Exchange(context.Background(), app, s, "scope", "sample")
	require.ErrorIs(t, err, ErrRevoked)
	require.NotContains(t, err.Error(), "do-not-forward")
}

func TestMerchantConfigNeedsIndependentKeyAndOwnerOnlyFile(t *testing.T) {
	app, _ := appFixture(t)
	path := filepath.Join(t.TempDir(), "private.json")
	raw, _ := json.Marshal(app.config)
	require.NoError(t, os.WriteFile(path, raw, 0600))
	t.Setenv("ISLE_AMAZON_OAUTH_CONFIG", path)
	t.Setenv("ISLE_AMAZON_GRANT_KEY", "")
	_, err := LoadApp()
	require.ErrorIs(t, err, ErrConfig)
	t.Setenv("ISLE_AMAZON_GRANT_KEY", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{27}, 32)))
	_, err = LoadApp()
	require.NoError(t, err)
	require.NoError(t, os.Chmod(path, 0644))
	_, err = LoadApp()
	require.ErrorIs(t, err, ErrConfig)
	for _, v := range []string{"http://desk.example.org", "https://desk.example.org/path", "https://user@desk.example.org", "https://example.org/?a=b"} {
		cfg := app.config
		cfg.Origin = v
		_, err := buildApp(cfg, bytes.Repeat([]byte{1}, 32))
		require.Error(t, err)
	}
}
