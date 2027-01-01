// Package support integrates a Chatwoot Application API into the authenticated
// WeKnora workspace. Neither an upstream URL nor an agent token comes from HTTP.
package support

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Tencent/WeKnora/internal/amazon"
)

type Config struct {
	Bindings []Binding `json:"bindings"`
}
type Binding struct {
	CopilotModelID string        `json:"copilot_model_id,omitempty"`
	Amazon         *amazon.Store `json:"amazon,omitempty"`
	ID             string        `json:"id"`
	Name           string        `json:"name"`
	TenantID       uint64        `json:"tenant_id"`
	BaseURL        string        `json:"base_url"`
	AccountID      int64         `json:"account_id"`
	InboxID        int64         `json:"inbox_id"`
	SnippetCodes   []string      `json:"snippet_codes,omitempty"`
	KnowledgeBases []string      `json:"knowledge_base_ids"`
	Members        []Member      `json:"members"`
	Disabled       bool          `json:"disabled"`
}
type Member struct {
	DisplayName  string `json:"display_name,omitempty"`
	AmazonReview bool   `json:"amazon_review,omitempty"`
	UserID       string `json:"user_id"`
	AgentID      int64  `json:"agent_id"`
	TokenFile    string `json:"token_file,omitempty"`
	TokenEnv     string `json:"token_env,omitempty"`
	Reply        bool   `json:"reply"`
	Manage       bool   `json:"manage"`
}
type Actor struct {
	Tenant uint64
	User   string
	Writer bool
}

type Grant struct {
	DelegationVersion string
	Binding
	Member
	Actor Actor
}

var (
	slug       = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)
	envKey     = regexp.MustCompile(`^CHATWOOT_[A-Z0-9_]{1,110}$`)
	secretFile = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,100}\.token$`)
	errInvalid = errors.New("invalid chatwoot binding configuration")
)

func loadConfig(path string) (Config, error) {
	var config Config
	if path == "" {
		return config, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return Config{}, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 1<<20+1))
	if err != nil || len(raw) > 1<<20 {
		return Config{}, errInvalid
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&config) != nil || d.Decode(new(any)) != io.EOF || config.Bindings == nil {
		return Config{}, errInvalid
	}
	keys := map[string]bool{}
	// A single seller can list in several marketplaces, never in two tenants.
	sellerTenants := map[string]uint64{}
	credentialOwners := map[string]string{}
	for i := range config.Bindings {
		b := &config.Bindings[i]
		if b.CopilotModelID != "" && !slug.MatchString(b.CopilotModelID) {
			return Config{}, errInvalid
		}
		if !slug.MatchString(b.ID) || keys[b.ID] || b.TenantID == 0 || strings.TrimSpace(b.Name) == "" || b.AccountID < 1 || b.InboxID < 1 || len(b.KnowledgeBases) > 32 {
			return Config{}, errInvalid
		}
		keys[b.ID] = true
		u, e := url.Parse(strings.TrimRight(b.BaseURL, "/"))
		if e != nil || u.User != nil || u.Hostname() == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
			return Config{}, errInvalid
		}
		host := strings.ToLower(u.Hostname())
		if u.Scheme != "https" && !(u.Scheme == "http" && (net.ParseIP(host).IsLoopback() || host == "localhost")) {
			return Config{}, errInvalid
		}
		u.Host = strings.ToLower(u.Host)
		if u.Port() == "443" && u.Scheme == "https" || u.Port() == "80" && u.Scheme == "http" {
			u.Host = host
			if strings.Contains(host, ":") {
				u.Host = "[" + host + "]"
			}
		}
		b.BaseURL = u.String()
		if b.Disabled {
			continue
		}
		endpoint := fmt.Sprintf("%s/%d/%d", b.BaseURL, b.AccountID, b.InboxID)
		if keys[endpoint] {
			return Config{}, errInvalid
		}
		keys[endpoint] = true
		if a := b.Amazon; a != nil {
			if a.Validate(b.BaseURL) != nil || a.Authorizer != "" && !slug.MatchString(a.Authorizer) {
				return Config{}, errInvalid
			}
			storeID := "amazon:" + a.SellerID + ":" + a.MarketplaceID
			mailbox := "mail:" + a.Mailbox
			if keys[storeID] || keys[mailbox] {
				return Config{}, errInvalid
			}
			keys[storeID] = true
			keys[mailbox] = true
			if tenant, found := sellerTenants[a.SellerID]; found && tenant != b.TenantID {
				return Config{}, errInvalid
			}
			sellerTenants[a.SellerID] = b.TenantID
			if file := a.CredentialsFile; file != "" {
				if owner, found := credentialOwners[file]; found && owner != a.SellerID {
					return Config{}, errInvalid
				}
				credentialOwners[file] = a.SellerID
			}
		}
		agents := map[int64]bool{}
		users := map[string]bool{}
		for _, m := range b.Members {
			if len(m.DisplayName) > 90 || strings.ContainsAny(m.DisplayName, "\n\r\x00") {
				return Config{}, errInvalid
			}
			if b.Amazon != nil && m.Reply || b.Amazon == nil && m.AmazonReview {
				return Config{}, errInvalid
			}
			if !slug.MatchString(m.UserID) || m.AgentID <= 0 || agents[m.AgentID] || users[m.UserID] {
				return Config{}, errInvalid
			}
			if (m.TokenFile == "") == (m.TokenEnv == "") || (m.TokenFile != "" && !secretFile.MatchString(m.TokenFile)) || (m.TokenEnv != "" && !envKey.MatchString(m.TokenEnv)) {
				return Config{}, errInvalid
			}
			users[m.UserID] = true
			agents[m.AgentID] = true
		}
		if len(b.SnippetCodes) > 100 {
			return Config{}, errInvalid
		}
		codes := map[string]bool{}
		for _, code := range b.SnippetCodes {
			if !slug.MatchString(code) || codes[code] {
				return Config{}, errInvalid
			}
			codes[code] = true
		}
		ids := map[string]bool{}
		for _, id := range b.KnowledgeBases {
			if !slug.MatchString(id) || ids[id] {
				return Config{}, errInvalid
			}
			ids[id] = true
		}
	}
	return config, nil
}

func (c Config) grants(a Actor) []Grant {
	var result []Grant
	for _, b := range c.Bindings {
		if b.Disabled || b.TenantID != a.Tenant {
			continue
		}
		for _, m := range b.Members {
			if a.User != "" && m.UserID == a.User {
				m.AmazonReview = b.Amazon != nil && m.AmazonReview && a.Writer
				m.Reply = b.Amazon == nil && m.Reply && a.Writer
				m.Manage = m.Manage && a.Writer
				result = append(result, Grant{Binding: b, Member: m, Actor: a})
			}
		}
	}
	return result
}

func (g Grant) secret(configPath string) (string, error) {
	value := ""
	if g.TokenEnv != "" {
		value = os.Getenv(g.TokenEnv)
	} else {
		root, err := os.OpenRoot(filepath.Dir(configPath))
		if err != nil {
			return "", errInvalid
		}
		defer root.Close()
		f, err := root.Open(g.TokenFile)
		if err != nil {
			return "", errInvalid
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
			return "", errInvalid
		}
		data, err := io.ReadAll(io.LimitReader(f, 4097))
		if err != nil {
			return "", errInvalid
		}
		value = string(data)
	}
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 4096 || strings.ContainsAny(value, " \t\r\n") {
		return "", errInvalid
	}
	return value, nil
}
