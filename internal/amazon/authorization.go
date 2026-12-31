package amazon

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// Website authorization is separate from the email channel. The client never
// signs in to Seller Central on a seller's behalf.
const (
	LoginPath    = "/api/v1/support/amazon/oauth/login"
	CallbackPath = "/api/v1/support/amazon/oauth/callback"
)

var (
	appID               = regexp.MustCompile(`^amzn1\.sellerapps\.app\.[a-zA-Z0-9-]{8,96}$`)
	currencyCode        = regexp.MustCompile(`^[A-Z]{3}$`)
	localeCode          = regexp.MustCompile(`^[a-zA-Z]{2,3}[-_][a-zA-Z]{2,4}$`)
	ErrNotParticipating = errors.New("merchant not active in the selected marketplace")
)

type key struct {
	Tenant         uint64
	Seller, Region string
}

func sellerKey(tenant uint64, s Store) key {
	return key{tenant, s.SellerID, markets[s.MarketplaceID].region}
}
func (c *Client) Forget(tenant uint64, s Store) {
	// Drop any currently cached LWA access token. The credential digest also
	// prevents reuse after a key rotation, replacement or new authorization.
	c.sessions.Delete(sellerKey(tenant, s))
}
func (s Store) SellerCentral() string {
	m, ok := markets[s.MarketplaceID]
	if !ok {
		return ""
	}
	if m.region == "eu" {
		return "https://sellercentral-europe.amazon.com"
	}
	return "https://sellercentral." + m.domain
}

type appConfig struct {
	ID       string `json:"application_id"`
	Origin   string `json:"public_origin"`
	ClientID string `json:"client_id"`
	Secret   string `json:"client_secret"`
	Draft    bool   `json:"draft"`
}
type App struct {
	config appConfig
	key    cipher.AEAD
}

// LoadApp fails closed. No implicit origin from Host, no fallback key and no
// search for credentials in a home directory. Keep key and ciphertext apart.
func LoadApp() (*App, error) {
	path := os.Getenv("ISLE_AMAZON_OAUTH_CONFIG")
	if path == "" {
		return nil, ErrConfig
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, ErrConfig
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Mode().Perm()&0077 != 0 || stat.Size() > 16384 {
		return nil, ErrConfig
	}
	body, err := io.ReadAll(io.LimitReader(file, 16385))
	if err != nil || len(body) > 16384 {
		return nil, ErrConfig
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	var cfg appConfig
	if d.Decode(&cfg) != nil || d.Decode(new(any)) != io.EOF {
		return nil, ErrConfig
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(os.Getenv("ISLE_AMAZON_GRANT_KEY"))
	if err != nil || len(raw) != 32 {
		return nil, ErrConfig
	}
	return buildApp(cfg, raw)
}
func validValue(v string, limit int) bool {
	return len(v) > 0 && len(v) <= limit && !strings.ContainsFunc(v, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) })
}
func buildApp(cfg appConfig, raw []byte) (*App, error) {
	origin, e := url.Parse(cfg.Origin)
	if e != nil || origin.Scheme != "https" || origin.Hostname() == "" || origin.User != nil || origin.Opaque != "" ||
		cfg.Origin != "https://"+origin.Host || !appID.MatchString(cfg.ID) || !validValue(cfg.ClientID, 512) || !validValue(cfg.Secret, 2048) ||
		len(raw) != 32 || bytes.Equal(raw, make([]byte, 32)) {
		return nil, ErrConfig
	}
	block, e := aes.NewCipher(raw)
	if e != nil {
		return nil, ErrConfig
	}
	box, e := cipher.NewGCMWithRandomNonce(block)
	if e != nil {
		return nil, ErrConfig
	}
	return &App{config: cfg, key: box}, nil
}
func (a *App) Origin() string   { return a.config.Origin }
func (a *App) Identity() string { return a.config.Origin + "|" + a.config.ID + "|" + a.config.ClientID }
func (a *App) Draft() bool      { return a.config.Draft }
func (a *App) protect(label string, record any) (string, error) {
	data, err := json.Marshal(record)
	if err != nil {
		return "", ErrConfig
	}
	sealed := a.key.Seal(nil, nil, data, []byte(a.Identity()+"|"+label))
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}
func (a *App) open(label, blob string, record any) error {
	if len(blob) > 32768 {
		return ErrConfig
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(blob)
	if err != nil {
		return ErrConfig
	}
	data, err := a.key.Open(nil, nil, raw, []byte(a.Identity()+"|"+label))
	if err != nil || json.Unmarshal(data, record) != nil {
		return ErrConfig
	}
	return nil
}

func (a *App) ConsentURL(s Store, state string) string {
	u := url.Values{"application_id": {a.config.ID}, "state": {state}}
	if a.config.Draft {
		u.Set("version", "beta")
	}
	return s.SellerCentral() + "/apps/authorize/consent?" + u.Encode()
}

// The optional login callback is not an open redirect. Accept only an exact
// Amazon confirm origin and this application's own path. Rebuild the query.
func (a *App) ContinueURL(s Store, callback, amazonState, state string) (string, error) {
	if !validValue(amazonState, 1024) || !validValue(state, 128) {
		return "", ErrAccess
	}
	path := "/apps/authorize/confirm/" + a.config.ID
	market, known := markets[s.MarketplaceID]
	if !known || s.Mode != ModeOAuth {
		return "", ErrScope
	}
	for _, origin := range []string{"https://amazon.com", "https://www.amazon.com", s.SellerCentral(), "https://" + market.domain, "https://www." + market.domain} {
		if callback != origin+path {
			continue
		}
		args := url.Values{"amazon_state": {amazonState}, "state": {state}, "redirect_uri": {a.Origin() + CallbackPath}}
		if a.config.Draft {
			args.Set("version", "beta")
		}
		return origin + path + "?" + args.Encode(), nil
	}
	return "", ErrAccess
}

// The only data carried between the dedicated GET bridge and authenticated
// POST is a short-lived, HttpOnly, authenticated envelope. The SPA never sees
// a code or stores an Amazon response in a URL, web storage, or analytics.
type Return struct {
	Phase       string
	Seller      string
	State       string
	Code        string
	AmazonState string
	Callback    string
	Deadline    int64
}

func (a *App) PackReturn(browser, phase string, q url.Values, now time.Time) (string, error) {
	if !validValue(browser, 96) || !accountName.MatchString(q.Get("selling_partner_id")) {
		return "", ErrAccess
	}
	for _, v := range q {
		if len(v) != 1 {
			return "", ErrAccess
		}
	}
	ticket := Return{Seller: q.Get("selling_partner_id"), Phase: phase, Deadline: now.Add(4 * time.Minute).Unix()}
	switch phase {
	case "login":
		ticket.Callback = q.Get("amazon_callback_uri")
		ticket.AmazonState = q.Get("amazon_state")
		if !validValue(ticket.Callback, 512) || !validValue(ticket.AmazonState, 1024) ||
			q.Get("version") != "" && (!a.config.Draft || q.Get("version") != "beta") {
			return "", ErrAccess
		}
	case "callback":
		ticket.Code, ticket.State = q.Get("spapi_oauth_code"), q.Get("state")
		if !validValue(ticket.Code, 1600) || !validValue(ticket.State, 128) {
			return "", ErrAccess
		}
	default:
		return "", ErrAccess
	}
	return a.protect("return:"+browser, ticket)
}
func (a *App) ReadReturn(browser, body string, now time.Time) (Return, error) {
	var ticket Return
	if a.open("return:"+browser, body, &ticket) != nil || ticket.Deadline <= now.Unix() {
		return Return{}, ErrAccess
	}
	return ticket, nil
}

type Profile struct {
	StoreName            string `json:"store_name"`
	Site                 string `json:"site"`
	Currency             string `json:"currency"`
	Language             string `json:"language"`
	Participating        bool   `json:"participating"`
	HasSuspendedListings bool   `json:"has_suspended_listings"`
}
type participationResponse struct {
	Payload []struct {
		StoreName string `json:"storeName"`
		Market    struct {
			ID       string `json:"id"`
			Currency string `json:"defaultCurrencyCode"`
			Language string `json:"defaultLanguageCode"`
		} `json:"marketplace"`
		Status struct {
			Active    bool `json:"isParticipating"`
			Suspended bool `json:"hasSuspendedListings"`
		} `json:"participation"`
	} `json:"payload"`
}
type sellerGrant struct {
	Refresh string
	Seller  string
	Market  string
	Profile Profile
}

func (c *Client) participation(ctx context.Context, s Store, token string) (Profile, error) {
	var response participationResponse
	if err := c.get(ctx, s, &access{}, token, "/sellers/v1/marketplaceParticipations", &response); err != nil {
		return Profile{}, err
	}
	var selected Profile
	for _, record := range response.Payload {
		if record.Market.ID != s.MarketplaceID {
			continue
		}
		if selected.Site != "" {
			return Profile{}, ErrScope
		}
		if !record.Status.Active {
			return Profile{}, ErrNotParticipating
		}
		name := strings.TrimSpace(record.StoreName)
		if len(name) > 256 || strings.ContainsFunc(name, unicode.IsControl) {
			return Profile{}, ErrOffline
		}
		selected = Profile{Site: s.View().Site, StoreName: name, Participating: true, HasSuspendedListings: record.Status.Suspended}
		if currencyCode.MatchString(record.Market.Currency) {
			selected.Currency = record.Market.Currency
		}
		if localeCode.MatchString(record.Market.Language) {
			selected.Language = record.Market.Language
		}
	}
	if selected.Site == "" {
		return Profile{}, ErrNotParticipating
	}
	return selected, nil
}

func (c *Client) Exchange(ctx context.Context, a *App, s Store, scope, code string) (string, Profile, error) {
	if a == nil || s.Mode != ModeOAuth || !validValue(code, 1600) || scope == "" {
		return "", Profile{}, ErrConfig
	}
	args := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {a.Origin() + CallbackPath}, "client_id": {a.config.ClientID}, "client_secret": {a.config.Secret}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.amazon.com/auth/o2/token", strings.NewReader(args.Encode()))
	if err != nil {
		return "", Profile{}, ErrConfig
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded;charset=UTF-8")
	var tokens struct {
		Refresh string `json:"refresh_token"`
		Access  string `json:"access_token"`
		Expires int    `json:"expires_in"`
	}
	if err = c.do(req, &tokens); err != nil {
		return "", Profile{}, err
	}
	if !validValue(tokens.Refresh, 4096) || !validValue(tokens.Access, 4096) || tokens.Expires <= 0 {
		return "", Profile{}, ErrAccess
	}
	profile, err := c.participation(ctx, s, tokens.Access)
	if err != nil {
		return "", Profile{}, err
	}
	blob, err := a.protect("grant:"+scope, sellerGrant{tokens.Refresh, s.SellerID, s.MarketplaceID, profile})
	return blob, profile, err
}
func (a *App) grant(s Store, scope, blob string) (sellerGrant, error) {
	var g sellerGrant
	if s.Mode != ModeOAuth || scope == "" || a.open("grant:"+scope, blob, &g) != nil || g.Seller != s.SellerID ||
		g.Market != s.MarketplaceID || !validValue(g.Refresh, 4096) || g.Profile.Site != s.View().Site || !g.Profile.Participating {
		return sellerGrant{}, ErrConfig
	}
	return g, nil
}
func (a *App) Profile(s Store, scope, blob string) (Profile, error) {
	g, err := a.grant(s, scope, blob)
	return g.Profile, err
}
func (a *App) credential(g sellerGrant) credentials {
	return credentials{SellerID: g.Seller, Marketplaces: []string{g.Market}, ClientID: a.config.ClientID, ClientSecret: a.config.Secret, RefreshToken: g.Refresh}
}
func (c *Client) Recheck(ctx context.Context, a *App, tenant uint64, s Store, scope, blob string) (string, error) {
	g, err := a.grant(s, scope, blob)
	if err != nil {
		return "", err
	}
	// Force a fresh refresh-token check when the merchant explicitly requests
	// verification. Do not rely on a possibly still valid cached access token.
	token, err := c.session(ctx, &access{}, a.credential(g))
	if err != nil {
		return "", err
	}
	g.Profile, err = c.participation(ctx, s, token)
	if err != nil {
		return "", err
	}
	c.Forget(tenant, s)
	return a.protect("grant:"+scope, g)
}
func (c *Client) LookupAuthorized(ctx context.Context, a *App, tenant uint64, s Store, scope, blob string, cd Candidate) (Summary, error) {
	if a == nil || tenant == 0 || cd.State() != "unique" {
		return Summary{}, ErrConfig
	}
	g, err := a.grant(s, scope, blob)
	if err != nil {
		return Summary{}, err
	}
	return c.lookupOrder(ctx, tenant, s, cd, a.credential(g))
}
