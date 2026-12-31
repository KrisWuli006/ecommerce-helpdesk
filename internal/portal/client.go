// Package portal implements a first-party, text-only website inbox.
// It uses the visitor protocol, never the operator's Application API or database.
package portal

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	errOffline = errors.New("channel unavailable")
	errExpired = errors.New("visitor session expired")
	errClosed  = errors.New("conversation closed")
	errBusy    = errors.New("rate limited")
)

type channel struct {
	base string
	site string
	http *http.Client
}

func newChannel(rawURL, site string) (*channel, error) {
	u, err := url.Parse(strings.TrimRight(rawURL, "/"))
	if err != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		(u.Scheme != "https" && !(u.Scheme == "http" && (net.ParseIP(u.Hostname()).IsLoopback() || u.Hostname() == "localhost"))) {
		return nil, errors.New("invalid inbox origin")
	}
	if len(site) < 8 || len(site) > 256 || strings.ContainsAny(site, " \r\n\t") {
		return nil, errors.New("invalid website configuration")
	}
	return &channel{base: u.String() + "/api/v1/widget/", site: site, http: &http.Client{
		Transport:     &http.Transport{MaxIdleConns: 24, MaxIdleConnsPerHost: 8, IdleConnTimeout: 60 * time.Second, TLSHandshakeTimeout: 5 * time.Second},
		Timeout:       12 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

// The upstream URL and path never come from the browser. A custom transport
// prevents proxy inheritance and the request cannot follow redirects.
func (ch *channel) call(ctx context.Context, endpoint, token string, query url.Values, body, out any) error {
	if query == nil {
		query = url.Values{}
	}
	query.Set("website_token", ch.site)
	method := http.MethodGet
	var data io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return errOffline
		}
		method = http.MethodPost
		data = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, ch.base+endpoint+"?"+query.Encode(), data)
	if err != nil {
		return errOffline
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Language", "zh-CN")
	if token != "" {
		req.Header.Set("X-Auth-Token", token)
	}
	res, err := ch.http.Do(req)
	if err != nil {
		return errOffline
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 401, 404:
		return errExpired
	case 403:
		return errClosed
	case 429:
		return errBusy
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return errOffline
	}
	if out == nil {
		return nil
	}
	const maxResponse = 4 << 20
	b, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil || len(b) > maxResponse || json.Unmarshal(b, out) != nil {
		return errOffline
	}
	return nil
}

type sessionInfo struct {
	Ref     string `json:"ref"`
	Token   string `json:"token"`
	Expires int64  `json:"expires"`
	Label   string `json:"label"`
}

func (ch *channel) start(ctx context.Context) (sessionInfo, error) {
	var result struct {
		Config struct {
			Auth    string `json:"auth_token"`
			Name    string `json:"website_name"`
			PreChat bool   `json:"pre_chat_form_enabled"`
		} `json:"website_channel_config"`
	}
	if err := ch.call(ctx, "config", "", nil, struct{}{}, &result); err != nil {
		return sessionInfo{}, err
	}
	c := result.Config
	if c.PreChat || c.Auth == "" || len(c.Auth) > 2048 || strings.ContainsAny(c.Auth, " \t\r\n") || len(c.Name) > 300 {
		// Do not skip mandatory pre-chat data on channels requiring it.
		return sessionInfo{}, errOffline
	}
	return sessionInfo{Ref: rand.Text(), Token: c.Auth, Label: c.Name, Expires: time.Now().Add(sessionLifetime).Unix()}, nil
}

type upstreamEvent struct {
	ID      int64           `json:"id"`
	At      int64           `json:"created_at"`
	Kind    json.RawMessage `json:"message_type"`
	Format  string          `json:"content_type"`
	Content string          `json:"content"`
	Private bool            `json:"private"`
	Attrs   struct {
		Deleted bool `json:"deleted"`
	} `json:"content_attributes"`
}
type message struct {
	ID   int64  `json:"id"`
	Time int64  `json:"time"`
	Mine bool   `json:"mine"`
	Text string `json:"text"`
}
type history struct {
	Ref      string    `json:"ref,omitempty"`
	Messages []message `json:"messages"`
	Before   int64     `json:"before"`
	After    int64     `json:"after"`
	More     bool      `json:"more"`
	Started  bool      `json:"started"`
	Label    string    `json:"label,omitempty"`
}

func (e upstreamEvent) project() (message, bool) {
	// Unlike agent responses, widget history omits "private" entirely and
	// filters internal messages upstream. Still reject an explicit private flag.
	if e.ID <= 0 || e.At <= 0 || e.Private || e.Attrs.Deleted || strings.TrimSpace(e.Content) == "" {
		return message{}, false
	}
	if e.Format != "" && e.Format != "text" && e.Format != "input_text" && e.Format != "input_textarea" {
		return message{}, false
	}
	var mine bool
	switch string(e.Kind) {
	case "0", `"incoming"`:
		mine = true
	case "1", `"outgoing"`:
	default:
		return message{}, false
	}
	return message{ID: e.ID, Time: e.At, Mine: mine, Text: e.Content}, true
}

func (ch *channel) list(ctx context.Context, s sessionInfo, before, after int64) (history, error) {
	q := url.Values{}
	limit := 20
	if before > 0 {
		q.Set("before", strconv.FormatInt(before, 10))
	}
	if after > 0 {
		q.Set("after", strconv.FormatInt(after, 10))
		limit = 100
	}
	var r struct {
		Payload []upstreamEvent `json:"payload"`
	}
	if err := ch.call(ctx, "messages", s.Token, q, nil, &r); err != nil {
		return history{}, err
	}
	if r.Payload == nil {
		return history{}, errOffline
	}
	out := history{Started: true, Ref: s.Ref, Label: s.Label, More: len(r.Payload) >= limit, Messages: []message{}}
	for _, e := range r.Payload {
		if e.ID <= 0 {
			return history{}, errOffline
		}
		if out.Before == 0 || out.Before > e.ID {
			out.Before = e.ID
		}
		out.After = max(out.After, e.ID)
		if m, ok := e.project(); ok {
			out.Messages = append(out.Messages, m)
		}
	}
	return out, nil
}
func (ch *channel) write(ctx context.Context, s sessionInfo, content, requestID string) (message, error) {
	body := map[string]any{"message": map[string]any{"content": content, "echo_id": requestID, "timestamp": time.Now().Unix()}}
	var response upstreamEvent
	if err := ch.call(ctx, "messages", s.Token, nil, body, &response); err != nil {
		return message{}, err
	}
	if m, ok := response.project(); ok && m.Mine {
		return m, nil
	}
	return message{}, errOffline
}
