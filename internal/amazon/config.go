// Package amazon provides read-only, explicitly initiated order lookups. The
// message channel and draft hand-off live in support, not in the SP-API client.
package amazon

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	ModeDemo  = "demo"
	ModeInbox = "inbox"
	ModeLive  = "sp-api"
	ModeOAuth = "oauth"
)

type Store struct {
	Authorizer      string `json:"authorizer_user_id,omitempty"`
	SellerID        string `json:"seller_id"`
	MarketplaceID   string `json:"marketplace_id"`
	Mailbox         string `json:"mailbox"`
	Mode            string `json:"mode"`
	CredentialsFile string `json:"credentials_file,omitempty"`
	ResponseHours   int    `json:"response_hours,omitempty"`
	IncludeActions  bool   `json:"include_actions,omitempty"`
}

// View is the complete, non-secret store projection sent to the browser.
type View struct {
	Site          string `json:"site"`
	Mode          string `json:"mode"`
	ResponseHours int    `json:"response_hours"`
	Portal        string `json:"portal,omitempty"`
}

type marketplace struct{ site, region, domain string }

// Fixed official marketplace IDs, hosts and regions. No URL is accepted from a
// request or a binding. Add new supported sites only after verifying their IDs.
var markets = map[string]marketplace{
	"ATVPDKIKX0DER":  {"US", "na", "amazon.com"},
	"A2EUQ1WTGCTBG2": {"CA", "na", "amazon.ca"},
	"A1AM78C64UM0Y8": {"MX", "na", "amazon.com.mx"},
	"A1F83G8C2ARO7P": {"UK", "eu", "amazon.co.uk"},
	"A1PA6795UKMFR9": {"DE", "eu", "amazon.de"},
	"A13V1IB3VIYZZH": {"FR", "eu", "amazon.fr"},
	"APJ6JRA9NG5V4":  {"IT", "eu", "amazon.it"},
	"A1RKKUPIHCS9HS": {"ES", "eu", "amazon.es"},
	"A1VC38T7YXB528": {"JP", "fe", "amazon.co.jp"},
	"A39IBJ37TRP1C6": {"AU", "fe", "amazon.com.au"},
}
var (
	ErrConfig      = errors.New("amazon configuration invalid")
	ErrRevoked     = errors.New("amazon grant no longer valid")
	ErrAccess      = errors.New("amazon authorization unavailable")
	ErrScope       = errors.New("amazon order outside bound marketplace")
	ErrOffline     = errors.New("amazon temporarily unavailable")
	ErrLimited     = errors.New("amazon lookup throttled")
	ErrMismatch    = errors.New("no verified order")
	credentialName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,90}\.amazon\.json$`)
	accountName    = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{2,63}$`)
	orderPattern   = regexp.MustCompile(`\b[0-9]{3}-[0-9]{7}-[0-9]{7}\b`)
)

func (s *Store) View() *View {
	if s == nil {
		return nil
	}
	m := markets[s.MarketplaceID]
	v := &View{Site: m.site, Mode: s.Mode, ResponseHours: s.ResponseHours}
	if v.ResponseHours == 0 {
		v.ResponseHours = 24
	}
	if s.Mode != ModeDemo {
		v.Portal = s.SellerCentral() + "/messaging/inbox"
	}
	return v
}

func (s Store) Validate(inboxOrigin string) error {
	_, known := markets[s.MarketplaceID]
	a, err := mail.ParseAddress(s.Mailbox)
	if !known || !accountName.MatchString(s.SellerID) || err != nil || a.Address != s.Mailbox || a.Name != "" ||
		len(s.Mailbox) > 254 || strings.ToLower(s.Mailbox) != s.Mailbox || s.ResponseHours < 0 || s.ResponseHours > 72 {
		return ErrConfig
	}
	if s.Mode != ModeOAuth && s.Mode != ModeDemo && s.Authorizer != "" {
		return ErrConfig
	}
	switch s.Mode {
	case ModeOAuth:
		if s.Authorizer == "" || strings.HasPrefix(s.SellerID, "DEMO_") || s.CredentialsFile != "" {
			return ErrConfig
		}
	case ModeDemo:
		u, err := url.Parse(inboxOrigin)
		if err != nil || !(net.ParseIP(u.Hostname()).IsLoopback() || u.Hostname() == "localhost") ||
			!strings.HasSuffix(s.Mailbox, ".example") || !strings.HasPrefix(s.SellerID, "DEMO_") {
			return ErrConfig
		}
	case ModeLive:
		if !credentialName.MatchString(s.CredentialsFile) || strings.HasPrefix(s.SellerID, "DEMO_") {
			return ErrConfig
		}
		return nil
	case ModeInbox:
		if s.IncludeActions {
			return ErrConfig
		}
	default:
		return ErrConfig
	}
	if s.CredentialsFile != "" {
		return ErrConfig
	}
	return nil
}

// Credentials are provisioned at merchant authorization time. The seller ID
// here is the operator-recorded authorizing merchant, not an order attribute.
type credentials struct {
	SellerID     string   `json:"seller_id"`
	Marketplaces []string `json:"marketplace_ids"`
	ClientID     string   `json:"client_id"`
	ClientSecret string   `json:"client_secret"`
	RefreshToken string   `json:"refresh_token"`
}

func (s Store) credentials(configPath string) (credentials, error) {
	var zero credentials
	if !credentialName.MatchString(s.CredentialsFile) {
		return zero, ErrConfig
	}
	dir, err := os.OpenRoot(filepath.Dir(configPath))
	if err != nil {
		return zero, ErrConfig
	}
	defer dir.Close()
	file, err := dir.Open(s.CredentialsFile)
	if err != nil {
		return zero, ErrConfig
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Mode().Perm()&0077 != 0 || stat.Size() > 16384 {
		return zero, ErrConfig
	}
	data, err := io.ReadAll(io.LimitReader(file, 16385))
	if err != nil || len(data) > 16384 {
		return zero, ErrConfig
	}
	decode := json.NewDecoder(bytes.NewReader(data))
	decode.DisallowUnknownFields()
	var c credentials
	if decode.Decode(&c) != nil || decode.Decode(new(any)) != io.EOF || c.SellerID != s.SellerID || !slices.Contains(c.Marketplaces, s.MarketplaceID) {
		return zero, ErrConfig
	}
	for _, v := range []string{c.ClientID, c.ClientSecret, c.RefreshToken} {
		if v == "" || len(v) > 4096 || strings.ContainsAny(v, " \t\n\r") {
			return zero, ErrConfig
		}
	}
	return c, nil
}

// Candidate holds only the evidence from the current authorized history page.
// It is never serialized; when two distinct numbers occur no one is guessed.
type Candidate struct {
	order     string
	ambiguous bool
}

func (c *Candidate) Observe(text string) {
	for _, id := range orderPattern.FindAllString(text, -1) {
		if c.order != "" && c.order != id {
			c.ambiguous = true
			return
		}
		c.order = id
	}
}
func (c Candidate) State() string {
	if c.ambiguous {
		return "multiple"
	}
	if c.order == "" {
		return "missing"
	}
	return "unique"
}
func Mask(text string) string {
	return orderPattern.ReplaceAllStringFunc(text, func(s string) string { return "•••-•••••••-•••" + s[len(s)-4:] })
}
func (c Candidate) Suffix() string {
	if c.State() != "unique" {
		return ""
	}
	return c.order[len(c.order)-4:]
}

// Reference is a case-local equality check, never a cross-store order key.
func (c Candidate) Reference(scope string) string {
	if c.State() != "unique" || scope == "" {
		return ""
	}
	digest := sha256.Sum256([]byte(scope + "\x00" + c.order))
	return hex.EncodeToString(digest[:])
}
