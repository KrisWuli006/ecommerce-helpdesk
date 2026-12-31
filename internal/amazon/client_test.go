package amazon

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

const exampleID = "000-0000000-0001001"
const channel = "http://127.0.0.1:18385"
const us = "ATVPDKIKX0DER"
const uk = "A1F83G8C2ARO7P"
const jp = "A1VC38T7YXB528"
const tokenResponse = `{"access_token":"test-session","expires_in":3600}`
const orderJSON = `{"order":{"orderId":"000-0000000-0001001","salesChannel":{"marketplaceId":"ATVPDKIKX0DER","channelName":"AMAZON"},"fulfillment":{"fulfilledBy":"MERCHANT","fulfillmentStatus":"SHIPPED"},"buyer":{"email":"never-share"},"recipient":{"name":"never-share"},"orderItems":[{"quantityOrdered":2,"product":{"asin":"B0DEMO1001","sellerSku":"never-share"}},{"quantityOrdered":1,"product":{"asin":"B0DEMO1001"}}]}}`

type roundTrip func(*http.Request) (*http.Response, error)

func (rt roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return rt(r) }
func respond(code int, value string) (*http.Response, error) {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(value)), Header: make(http.Header)}, nil
}
func fixture(t *testing.T) (Store, string, Candidate) {
	t.Helper()
	dir := t.TempDir()
	s := Store{SellerID: "SELLER_A", MarketplaceID: us, Mode: ModeLive, Mailbox: "support@example.org", CredentialsFile: "us.amazon.json"}
	data := `{"seller_id":"SELLER_A","marketplace_ids":["ATVPDKIKX0DER","A1F83G8C2ARO7P","A1VC38T7YXB528"],"client_id":"test-client","client_secret":"not-a-real-grant","refresh_token":"fixture-refresh"}`
	require.NoError(t, os.WriteFile(filepath.Join(dir, s.CredentialsFile), []byte(data), 0600))
	var candidate Candidate
	candidate.Observe("Question about " + exampleID)
	return s, filepath.Join(dir, "bindings.json"), candidate
}
func TestStoreValidationAndMasks(t *testing.T) {
	s, _, cd := fixture(t)
	require.NoError(t, s.Validate(channel))
	require.Contains(t, s.View().Portal, "sellercentral.amazon.com/")
	require.Equal(t, 24, s.View().ResponseHours)
	require.Equal(t, "1001", cd.Suffix())
	cd.Observe("repeat " + exampleID)
	require.Equal(t, "unique", cd.State())
	require.NotContains(t, Mask("Order #"+exampleID), exampleID)
	cd.Observe("000-0000000-0001002")
	require.Equal(t, "multiple", cd.State())
	require.Empty(t, cd.Suffix())
	for _, bad := range []string{"1-2-3", "x000-0000000-0001001", "000-0000000-00010010"} {
		var c Candidate
		c.Observe(bad)
		require.Equal(t, "missing", c.State())
	}
	for _, patch := range []func(*Store){
		func(s *Store) { s.Mode = "live" },
		func(s *Store) { s.MarketplaceID = "unknown" },
		func(s *Store) { s.CredentialsFile = "../foo.amazon.json" },
		func(s *Store) { s.Mailbox = "X <x@example.org>" },
		func(s *Store) { s.ResponseHours = 73 },
		func(s *Store) { s.Mode = ModeInbox },
	} {
		tmp := s
		patch(&tmp)
		require.ErrorIs(t, tmp.Validate(channel), ErrConfig)
	}
}
func TestBoundOrderRequestProjectionAndActionAllowlist(t *testing.T) {
	s, path, cd := fixture(t)
	s.IncludeActions = true
	c := New()
	var calls int
	c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, "https", r.URL.Scheme)
		require.Empty(t, r.Header.Get("Authorization"))
		switch calls {
		case 1:
			require.Equal(t, "POST", r.Method)
			require.Equal(t, "https://api.amazon.com/auth/o2/token", r.URL.String())
			require.NoError(t, r.ParseForm())
			require.Equal(t, "fixture-refresh", r.PostForm.Get("refresh_token"))
			require.Equal(t, "refresh_token", r.PostForm.Get("grant_type"))
			return respond(200, tokenResponse)
		case 2, 4:
			require.Equal(t, "GET", r.Method)
			require.Equal(t, "https://sellingpartnerapi-na.amazon.com/orders/2026-01-01/orders/"+exampleID+"?includedData=FULFILLMENT", r.URL.String())
			require.Equal(t, "test-session", r.Header.Get("x-amz-access-token"))
			require.NotEmpty(t, r.Header.Get("x-amz-date"))
			return respond(200, orderJSON)
		case 3, 5:
			require.Equal(t, "GET", r.Method)
			require.Equal(t, "/messaging/v1/orders/"+exampleID, r.URL.Path)
			require.Equal(t, us, r.URL.Query().Get("marketplaceIds"))
			return respond(200, `{"_links":{"actions":[{"href":"https://never-share.example","name":"invoice"},{"name":"invoice"},{"name":"unverified-field"}]}}`)
		}
		t.Fatal("unexpected external call")
		return nil, nil
	})
	for range 2 {
		summary, err := c.Lookup(context.Background(), 7, path, s, cd)
		require.NoError(t, err)
		require.Equal(t, 3, summary.Quantity)
		require.Equal(t, "SHIPPED", summary.Status)
		require.Equal(t, []string{"B0DEMO1001"}, summary.ASINs)
		require.Equal(t, []string{"invoice"}, summary.Actions)
		raw, _ := json.Marshal(summary)
		for _, secret := range []string{exampleID, "fixture-refresh", "test-session", "never-share", "unverified-field", s.Mailbox, s.SellerID} {
			require.NotContains(t, string(raw), secret)
		}
	}
	require.Equal(t, 5, calls)
	_, err := c.Lookup(context.Background(), 7, path, s, cd)
	require.ErrorIs(t, err, ErrLimited)
}
func TestRejectWrongOrdersSitesAndUnknownChannel(t *testing.T) {
	s, path, cd := fixture(t)
	for _, data := range []string{
		strings.ReplaceAll(orderJSON, us, uk), strings.ReplaceAll(orderJSON, exampleID, "000-0000000-0009999"),
		strings.ReplaceAll(orderJSON, "AMAZON", "NON_AMAZON"), "{}",
	} {
		c := New()
		c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.Method == "POST" {
				return respond(200, tokenResponse)
			}
			return respond(200, data)
		})
		got, err := c.Lookup(context.Background(), 1, path, s, cd)
		require.ErrorIs(t, err, ErrScope)
		require.Empty(t, got)
	}
}
func TestNoNetworkWhenDemoInboxOnlyOrMissingAuthorization(t *testing.T) {
	s, path, cd := fixture(t)
	c := New()
	c.http.Transport = roundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected call"); return nil, nil })
	wrong := s
	wrong.SellerID = "OTHER"
	_, err := c.Lookup(context.Background(), 5, path, wrong, cd)
	require.ErrorIs(t, err, ErrConfig)
	wrong = s
	wrong.MarketplaceID = "A1PA6795UKMFR9"
	_, err = c.Lookup(context.Background(), 5, path, wrong, cd)
	require.ErrorIs(t, err, ErrConfig)
	require.NoError(t, os.Chmod(filepath.Join(filepath.Dir(path), s.CredentialsFile), 0644))
	_, err = c.Lookup(context.Background(), 5, path, s, cd)
	require.ErrorIs(t, err, ErrConfig)
	s.Mode = ModeInbox
	s.CredentialsFile = ""
	_, err = c.Lookup(context.Background(), 5, path, s, cd)
	require.ErrorIs(t, err, ErrConfig)
	s.SellerID = "DEMO_TRAIL"
	s.Mailbox = "us@trail.example"
	s.Mode = ModeDemo
	require.NoError(t, s.Validate(channel))
	require.ErrorIs(t, s.Validate("https://test.example.org"), ErrConfig)
	demo, err := c.Lookup(context.Background(), 5, path, s, cd)
	require.NoError(t, err)
	require.Equal(t, "demo", demo.Mode)
	require.Empty(t, s.View().Portal)
	s.MarketplaceID = uk
	_, err = c.Lookup(context.Background(), 5, path, s, cd)
	require.ErrorIs(t, err, ErrMismatch)
}
func TestTokenIsolationRotationAndRegionalEndpoints(t *testing.T) {
	s, path, cd := fixture(t)
	c := New()
	var oauth int
	for _, tc := range []struct {
		tenant         uint64
		market, region string
		rotate         bool
	}{
		{1, us, "na", false}, {2, us, "na", false}, {2, us, "na", true}, {2, uk, "eu", false}, {2, jp, "fe", false},
	} {
		if tc.rotate {
			file := filepath.Join(filepath.Dir(path), s.CredentialsFile)
			data, err := os.ReadFile(file)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(file, []byte(strings.Replace(string(data), "fixture-refresh", "rotated", 1)), 0600))
		}
		s.MarketplaceID = tc.market
		c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.Method == "POST" {
				oauth++
				return respond(200, tokenResponse)
			}
			require.Equal(t, "sellingpartnerapi-"+tc.region+".amazon.com", r.URL.Host)
			return respond(200, strings.ReplaceAll(orderJSON, us, s.MarketplaceID))
		})
		_, err := c.Lookup(context.Background(), tc.tenant, path, s, cd)
		require.NoError(t, err)
	}
	require.Equal(t, 5, oauth)
}
func TestConcurrentAccessAndPartialFailure(t *testing.T) {
	s, path, cd := fixture(t)
	s.IncludeActions = true
	c := New()
	var oauth atomic.Int32
	c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method == "POST" {
			oauth.Add(1)
			return respond(200, tokenResponse)
		}
		if strings.HasPrefix(r.URL.Path, "/messaging/") {
			return respond(429, "secret-error")
		}
		return respond(200, orderJSON)
	})
	var wg sync.WaitGroup
	var ok atomic.Int32
	for range 2 {
		wg.Go(func() {
			summary, err := c.Lookup(context.Background(), 1, path, s, cd)
			if err == nil && summary.ActionState == "unavailable" && summary.Quantity == 3 {
				ok.Add(1)
			}
		})
	}
	wg.Wait()
	require.EqualValues(t, 1, oauth.Load())
	require.EqualValues(t, 2, ok.Load())
}
func TestInvalidUpstreamNeverForwardsRawResponse(t *testing.T) {
	s, path, cd := fixture(t)
	cases := map[int]error{401: ErrAccess, 429: ErrLimited, 500: ErrOffline, 404: ErrMismatch, 302: ErrOffline, 200: ErrOffline}
	for status, expected := range cases {
		c := New()
		c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.Method == "POST" {
				return respond(200, tokenResponse)
			}
			return respond(status, "untrusted-response")
		})
		_, err := c.Lookup(context.Background(), 7, path, s, cd)
		require.ErrorIs(t, err, expected)
		require.NotContains(t, err.Error(), "untrusted-response")
	}
}
