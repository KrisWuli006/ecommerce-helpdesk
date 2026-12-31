package portal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

const visitOrigin = "https://support.example.org"
const visitID = "12345678901234567890123456789012"
const testMessage = `{"id":"12345678901234567890123456789012","text":"Hello"}`

type fixture struct {
	handler  http.Handler
	options  Options
	requests atomic.Int32
	writes   atomic.Int32
	seen     atomic.Int32
	failed   atomic.Bool
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{}
	channel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.requests.Add(1)
		if r.URL.Query().Get("website_token") != "example-site" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected credential")
			http.Error(w, "bad request", 400)
			return
		}
		if r.URL.Path == "/api/v1/widget/config" && r.Method == "POST" {
			fmt.Fprintf(w, `{"website_channel_config":{"website_name":"Test","auth_token":"private-auth-%d"},"contact":{"email":"never-send","pubsub_token":"never-send"}}`, f.requests.Load())
			return
		}
		if !strings.HasPrefix(r.Header.Get("X-Auth-Token"), "private-auth-") {
			t.Error("missing visitor token")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/widget/messages":
			fmt.Fprint(w, `{"payload":[{"id":10,"created_at":10,"message_type":0,"content":"Hello"},{"id":11,"created_at":11,"message_type":"outgoing","content":"Reply","sender":{"email":"never-send"}},{"id":12,"created_at":12,"message_type":1,"content":"never-send","private":true},{"id":13,"created_at":13,"message_type":2,"content":"never-send"},{"id":14,"message_type":1,"content":"never-send","created_at":14,"content_attributes":{"deleted":true}},{"id":15,"created_at":15,"message_type":3,"content":"never-send"}]}`)
		case "POST /api/v1/widget/messages":
			f.writes.Add(1)
			var body struct {
				Message struct {
					Content string `json:"content"`
					Echo    string `json:"echo_id"`
				} `json:"message"`
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil || body.Message.Content != "Hello" || body.Message.Echo != visitID {
				t.Error("unexpected submission")
			}
			if f.failed.Load() {
				http.Error(w, "never-send", 500)
				return
			}
			fmt.Fprint(w, `{"id":10,"created_at":123,"content":"Hello","message_type":0}`)
		case "POST /api/v1/widget/conversations/update_last_seen":
			f.seen.Add(1)
			w.WriteHeader(200)
		default:
			t.Errorf("unexpected endpoint %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(channel.Close)
	f.options = Options{Origin: visitOrigin, Upstream: channel.URL, WebsiteToken: "example-site", Key: bytes.Repeat([]byte{12}, 32), Title: "Example <store>"}
	h, err := New(f.options)
	require.NoError(t, err)
	f.handler = h
	return f
}

type visitor struct {
	cookie *http.Cookie
	ref    string
}

func (f *fixture) call(v visitor, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, visitOrigin+path, strings.NewReader(body))
	if v.cookie != nil {
		r.AddCookie(v.cookie)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", visitOrigin)
	r.Header.Set("X-Portal", "1")
	r.Header.Set("X-Visit", v.ref)
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	return w
}
func (f *fixture) start(t *testing.T) visitor {
	t.Helper()
	w := f.call(visitor{}, "POST", "/portal/session", "")
	require.Equal(t, 201, w.Code)
	require.NotContains(t, w.Body.String(), "private-auth")
	require.NotContains(t, w.Body.String(), "never-send")
	c := w.Result().Cookies()[0]
	require.True(t, c.Secure && c.HttpOnly && c.SameSite == http.SameSiteStrictMode)
	var v struct {
		Ref string `json:"ref"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &v))
	require.NotEmpty(t, v.Ref)
	return visitor{c, v.Ref}
}
func TestNewVisitorAndMessageProjection(t *testing.T) {
	f := newFixture(t)
	w := f.call(visitor{}, "GET", "/portal/messages", "")
	require.Equal(t, 200, w.Code)
	require.Zero(t, f.requests.Load())
	v := f.start(t)
	w = f.call(v, "GET", "/portal/messages", "")
	require.Equal(t, 200, w.Code)
	require.NotContains(t, w.Body.String(), "never-send")
	var h history
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &h))
	require.Len(t, h.Messages, 2)
	require.True(t, h.Messages[0].Mine)
	require.False(t, h.Messages[1].Mine)
	require.EqualValues(t, 10, h.Before)
	require.EqualValues(t, 15, h.After)
	require.Zero(t, f.seen.Load())
	require.Equal(t, 204, f.call(v, "POST", "/portal/seen", "").Code)
	require.EqualValues(t, 1, f.seen.Load())
	revoked := f.call(v, "DELETE", "/portal/session", "")
	require.Less(t, revoked.Result().Cookies()[0].MaxAge, 0)
}
func TestVisitorRejectsOtherTabOtherOriginAndOtherInbox(t *testing.T) {
	f := newFixture(t)
	a, b := f.start(t), f.start(t)
	mixed := visitor{b.cookie, a.ref}
	require.Equal(t, 412, f.call(mixed, "POST", "/portal/messages", testMessage).Code)
	require.Equal(t, 412, f.call(mixed, "GET", "/portal/messages", "").Code)
	r := httptest.NewRequest("POST", visitOrigin+"/portal/seen", nil)
	r.Header.Set("Origin", "https://elsewhere.example.org")
	r.Header.Set("X-Portal", "1")
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	require.Equal(t, 403, w.Code)
	other := f.options
	other.WebsiteToken = "another-website"
	h, err := New(other)
	require.NoError(t, err)
	f.handler = h
	require.Equal(t, 401, f.call(a, "GET", "/portal/messages", "").Code)
	require.EqualValues(t, 2, f.requests.Load())
}
func TestVisitorPreservesIsolationAndWriteShape(t *testing.T) {
	f := newFixture(t)
	v := f.start(t)
	for _, p := range []string{"?before=2&after=1", "?before=-1", "?conversation_id=9", "?after=4&after=7"} {
		require.Equal(t, 400, f.call(v, "GET", "/portal/messages"+p, "").Code)
	}
	for _, body := range []string{`{}`, testMessage + `{}`, strings.Replace(testMessage, "Hello", "  ", 1), strings.Replace(testMessage, "Hello", strings.Repeat("好", 2001), 1), strings.Replace(testMessage, "{", `{"sender":15,`, 1)} {
		require.Equal(t, 400, f.call(v, "POST", "/portal/messages", body).Code)
	}
	require.Zero(t, f.writes.Load())
}
func TestVisitorDuplicateAndAmbiguousOutcome(t *testing.T) {
	f := newFixture(t)
	v := f.start(t)
	var ok, conflict atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			switch f.call(v, "POST", "/portal/messages", testMessage).Code {
			case 201:
				ok.Add(1)
			case 409:
				conflict.Add(1)
			}
		})
	}
	wg.Wait()
	require.EqualValues(t, 1, ok.Load())
	require.EqualValues(t, 7, conflict.Load())
	require.EqualValues(t, 1, f.writes.Load())
	f.failed.Store(true)
	other := f.start(t)
	w := f.call(other, "POST", "/portal/messages", testMessage)
	require.Equal(t, 503, w.Code)
	require.NotContains(t, w.Body.String(), "never-send")
	require.Equal(t, 409, f.call(other, "POST", "/portal/messages", testMessage).Code)
	require.EqualValues(t, 2, f.writes.Load())
}
func TestPortalServesOnlyPublicAssets(t *testing.T) {
	f := newFixture(t)
	for _, path := range []string{"/", "/mark.svg", "/coast.svg", "/desk.js", "/desk.css"} {
		w := f.call(visitor{}, "GET", path, "")
		require.Equal(t, 200, w.Code, path)
		require.Contains(t, w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'")
		require.NotContains(t, w.Body.String(), "<store>")
		require.NotRegexp(t, "(?i)chatwoot|weknora|example-site", w.Body.String())
	}
	require.Equal(t, 404, f.call(visitor{}, "GET", "/identity.json", "").Code)
	require.Contains(t, f.call(visitor{}, "GET", "/notices.txt", "").Body.String(), "Tencent")
	require.Zero(t, f.requests.Load())
}
func TestPortalRequiresValidOrigins(t *testing.T) {
	f := newFixture(t)
	for _, url := range []string{"http://insecure.example", "https://name@example.org", "https://example.org/path", "https://example.org?test", "file:///tmp"} {
		o := f.options
		o.Upstream = url
		_, err := New(o)
		require.Error(t, err)
	}
}
