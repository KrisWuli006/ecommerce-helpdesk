package portal

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"math"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Tencent/WeKnora/frontend/product"
)

//go:embed site/*
var pages embed.FS

const (
	sessionLifetime = 24 * time.Hour
	cookieName      = "isle_guest"
	pathPrefix      = "/portal/"
)

var keyPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

type Options struct {
	Origin       string
	Upstream     string
	WebsiteToken string
	Title        string
	Key          []byte
}

type server struct {
	channel  *channel
	aead     cipher.AEAD
	origin   *url.URL
	audience []byte
	requests reservations
}

func New(o Options) (http.Handler, error) {
	origin, err := url.Parse(o.Origin)
	if err != nil || origin.Hostname() == "" || origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" || origin.ForceQuery ||
		(origin.Scheme != "https" && !(origin.Scheme == "http" && (origin.Hostname() == "127.0.0.1" || origin.Hostname() == "localhost"))) {
		return nil, errors.New("invalid portal origin")
	}
	ch, err := newChannel(o.Upstream, o.WebsiteToken)
	if err != nil {
		return nil, err
	}
	if len(o.Key) != 32 {
		return nil, errors.New("visitor session key requires 32 bytes")
	}
	block, err := aes.NewCipher(o.Key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	s := &server{origin: origin, channel: ch, aead: aead, audience: []byte(o.Origin + "\n" + ch.base + "\n" + ch.site)}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /portal/session", s.start)
	mux.HandleFunc("DELETE /portal/session", s.forget)
	mux.HandleFunc("GET /portal/messages", s.list)
	mux.HandleFunc("POST /portal/messages", s.write)
	mux.HandleFunc("POST /portal/seen", s.seen)
	shell, err := template.ParseFS(pages, "site/index.html")
	if err != nil {
		return nil, err
	}
	var page bytes.Buffer
	if err = shell.Execute(&page, map[string]string{"Brand": product.Brand().Name, "Title": o.Title}); err != nil {
		return nil, err
	}
	for path, asset := range map[string]string{"/{$}": page.String(), "/mark.svg": product.Mark, "/coast.svg": product.Coast, "/notices.txt": product.Notices, "/desk.css": "", "/desk.js": ""} {
		contentType := mime.TypeByExtension(".html")
		if path != "/{$}" {
			contentType = mime.TypeByExtension(path[strings.LastIndexByte(path, '.'):])
		}
		if asset == "" {
			raw, e := pages.ReadFile("site" + path)
			if e != nil {
				return nil, e
			}
			asset = string(raw)
		}
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", contentType)
			_, _ = io.WriteString(w, asset)
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; form-action 'self'")
		if !strings.EqualFold(r.Host, origin.Host) {
			failure(w, 403, "ORIGIN")
			return
		}
		if strings.HasPrefix(r.URL.Path, pathPrefix) {
			if r.Header.Get("X-Portal") != "1" || (r.Method != "GET" && r.Header.Get("Origin") != o.Origin) {
				failure(w, 403, "ORIGIN")
				return
			}
			if r.URL.Path != "/portal/messages" || r.Method != "GET" {
				if r.URL.RawQuery != "" {
					failure(w, 400, "INVALID")
					return
				}
			}
		}
		// An old tab cannot send its draft into a new visitor's session
		// after another tab ends a visit. The public ref is not a credential.
		if strings.HasPrefix(r.URL.Path, pathPrefix) {
			if active, ok := s.session(r); ok {
				ref := r.Header.Get("X-Visit")
				if (r.Method != "GET" || ref != "") && ref != active.Ref {
					failure(w, 412, "VISIT_CHANGED")
					return
				}
			}
		}
		mux.ServeHTTP(w, r)
	}), nil
}

func send(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func failure(w http.ResponseWriter, status int, code string) {
	send(w, status, map[string]string{"error": code})
}
func failRemote(w http.ResponseWriter, err error) {
	switch err {
	case errExpired:
		failure(w, 401, "EXPIRED")
	case errClosed:
		failure(w, 403, "CLOSED")
	case errBusy:
		w.Header().Set("Retry-After", "15")
		failure(w, 429, "BUSY")
	default:
		failure(w, 503, "OFFLINE")
	}
}

func (s *server) session(r *http.Request) (sessionInfo, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil || len(c.Value) > 4096 {
		return sessionInfo{}, false
	}
	b, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return sessionInfo{}, false
	}
	raw, err := s.aead.Open(nil, nil, b, s.audience)
	var info sessionInfo
	if err != nil || json.Unmarshal(raw, &info) != nil || info.Ref == "" || info.Token == "" || time.Now().Unix() >= info.Expires {
		return sessionInfo{}, false
	}
	return info, true
}
func (s *server) setCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: value, Path: pathPrefix, HttpOnly: true, Secure: s.origin.Scheme == "https", SameSite: http.SameSiteStrictMode, MaxAge: maxAge})
}
func (s *server) start(w http.ResponseWriter, r *http.Request) {
	if active, ok := s.session(r); ok {
		send(w, 200, map[string]string{"ref": active.Ref})
		return
	}
	if _, err := r.Cookie(cookieName); err == nil {
		failRemote(w, errExpired)
		return
	}
	session, err := s.channel.start(r.Context())
	if err != nil {
		failRemote(w, err)
		return
	}
	raw, _ := json.Marshal(session)
	value := base64.RawURLEncoding.EncodeToString(s.aead.Seal(nil, nil, raw, s.audience))
	if len(value) > 3800 {
		failRemote(w, errOffline)
		return
	}
	s.setCookie(w, value, int(sessionLifetime.Seconds()))
	send(w, 201, map[string]string{"ref": session.Ref})
}
func (s *server) forget(w http.ResponseWriter, _ *http.Request) {
	s.setCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) list(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q) > 1 {
		failure(w, 400, "INVALID")
		return
	}
	var before, after int64
	for k, values := range q {
		if len(values) != 1 || (k != "before" && k != "after") {
			failure(w, 400, "INVALID")
			return
		}
		n, err := strconv.ParseInt(values[0], 10, 64)
		if err != nil || n < 1 || n > math.MaxInt32 {
			failure(w, 400, "INVALID")
			return
		}
		if k == "before" {
			before = n
		} else {
			after = n
		}
	}
	session, ok := s.session(r)
	if !ok {
		if _, err := r.Cookie(cookieName); err == nil {
			failRemote(w, errExpired)
			return
		}
		send(w, 200, history{Messages: []message{}})
		return
	}
	h, err := s.channel.list(r.Context(), session, before, after)
	if err != nil {
		failRemote(w, err)
		return
	}
	send(w, 200, h)
}

func (s *server) seen(w http.ResponseWriter, r *http.Request) {
	session, ok := s.session(r)
	if !ok {
		failRemote(w, errExpired)
		return
	}
	if err := s.channel.call(r.Context(), "conversations/update_last_seen", session.Token, nil, struct{}{}, nil); err != nil {
		failRemote(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) write(w http.ResponseWriter, r *http.Request) {
	session, ok := s.session(r)
	if !ok {
		failRemote(w, errExpired)
		return
	}
	var cmd struct {
		Text string `json:"text"`
		ID   string `json:"id"`
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if err != nil || media != "application/json" || decoder.Decode(&cmd) != nil || decoder.Decode(new(any)) != io.EOF || !keyPattern.MatchString(cmd.ID) {
		failure(w, 400, "INVALID")
		return
	}
	cmd.Text = strings.TrimSpace(cmd.Text)
	if cmd.Text == "" || utf8.RuneCountInString(cmd.Text) > 2000 {
		failure(w, 400, "INVALID")
		return
	}
	key := sha256.Sum256([]byte(session.Token + "\n" + cmd.ID))
	if !s.requests.reserve(key) {
		failure(w, 409, "CHECK_HISTORY")
		return
	}
	msg, err := s.channel.write(r.Context(), session, cmd.Text, cmd.ID)
	if err != nil {
		failRemote(w, err)
		return
	}
	send(w, 201, msg)
}

// A short, bounded replay guard for a single local portal process. No message
// bodies or auth tokens are retained. Unknown outcomes must be checked by the
// visitor, not replayed by an automatic retry.
type reservations struct {
	mu    sync.Mutex
	keys  map[[32]byte]time.Time
	sweep time.Time
}

func (r *reservations) reserve(key [32]byte) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	if r.keys == nil {
		r.keys = make(map[[32]byte]time.Time)
	}
	if now.After(r.sweep) {
		for k, expires := range r.keys {
			if now.After(expires) {
				delete(r.keys, k)
			}
		}
		r.sweep = now.Add(time.Minute)
	}
	if len(r.keys) >= 16384 || now.Before(r.keys[key]) {
		return false
	}
	r.keys[key] = now.Add(10 * time.Minute)
	return true
}
