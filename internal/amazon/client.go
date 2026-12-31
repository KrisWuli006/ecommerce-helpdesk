package amazon

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// No raw upstream fields, HTML, names, IDs, addresses, prices or links are
// forwarded. Actions are capability hints, never a request to send a message.
type Summary struct {
	Site         string   `json:"site"`
	Mode         string   `json:"mode"`
	NumberSuffix string   `json:"number_suffix"`
	FulfilledBy  string   `json:"fulfilled_by"`
	Status       string   `json:"status"`
	Quantity     int      `json:"quantity"`
	ASINs        []string `json:"asins"`
	ActionState  string   `json:"action_state"`
	Actions      []string `json:"actions"`
}

type orderResponse struct {
	Order struct {
		ID      string `json:"orderId"`
		Channel struct {
			Name   string `json:"channelName"`
			Market string `json:"marketplaceId"`
		} `json:"salesChannel"`
		Fulfillment struct {
			Status      string `json:"fulfillmentStatus"`
			FulfilledBy string `json:"fulfilledBy"`
		} `json:"fulfillment"`
		Items []struct {
			Quantity int `json:"quantityOrdered"`
			Product  struct {
				ASIN string `json:"asin"`
			} `json:"product"`
		} `json:"orderItems"`
	} `json:"order"`
}

type actionResponse struct {
	Links struct {
		Actions []struct {
			Name string `json:"name"`
		} `json:"actions"`
	} `json:"_links"`
}
type access struct {
	mu      sync.Mutex
	digest  [32]byte
	value   string
	expires time.Time
	limit   *rate.Limiter
}
type Client struct {
	http     *http.Client
	sessions sync.Map
}

func New() *Client {
	return NewWithTransport(&http.Transport{MaxIdleConns: 12, MaxIdleConnsPerHost: 4, IdleConnTimeout: time.Minute, TLSHandshakeTimeout: 5 * time.Second})
}

// NewWithTransport lets contract tests provide a private HTTP fixture without
// changing endpoints, redirect policy, or any global network configuration.
func NewWithTransport(transport http.RoundTripper) *Client {
	return &Client{http: &http.Client{
		Timeout:       8 * time.Second,
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *Client) do(req *http.Request, out any) error {
	req.Header.Set("User-Agent", "IsleDesk/2.3 (Language=Go; Platform=Server)")
	response, err := c.http.Do(req)
	if err != nil {
		return ErrOffline
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusBadRequest:
		if req.URL.Host == "api.amazon.com" && req.URL.Path == "/auth/o2/token" {
			var problem struct {
				Code string `json:"error"`
			}
			if json.NewDecoder(io.LimitReader(response.Body, 8192)).Decode(&problem) == nil && problem.Code == "invalid_grant" {
				return ErrRevoked
			}
		}
		return ErrAccess
	case 401, 403:
		return ErrAccess
	case 429:
		return ErrLimited
	case 404:
		return ErrMismatch
	}
	if response.StatusCode != http.StatusOK {
		return ErrOffline
	}
	const maxBody = 2 << 20
	data, err := io.ReadAll(io.LimitReader(response.Body, maxBody+1))
	if err != nil || len(data) > maxBody || json.Unmarshal(data, out) != nil {
		return ErrOffline
	}
	return nil
}
func (c *Client) session(ctx context.Context, account *access, credential credentials) (string, error) {
	// Keep one in-memory token per tenant and seller. A rotated secret or
	// grant invalidates it immediately; never persist or log the token.
	data, _ := json.Marshal(credential)
	digest := sha256.Sum256(data)
	account.mu.Lock()
	defer account.mu.Unlock()
	if ctx.Err() != nil {
		return "", ErrOffline
	}
	if account.digest == digest && account.value != "" && time.Now().Before(account.expires) {
		return account.value, nil
	}
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {credential.RefreshToken}, "client_id": {credential.ClientID}, "client_secret": {credential.ClientSecret}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.amazon.com/auth/o2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", ErrOffline
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded;charset=UTF-8")
	var token struct {
		Value   string `json:"access_token"`
		Expires int    `json:"expires_in"`
	}
	if err = c.do(req, &token); err != nil {
		return "", err
	}
	if token.Value == "" || len(token.Value) > 2048 || strings.ContainsAny(token.Value, " \t\n\r") || token.Expires <= 0 {
		return "", ErrAccess
	}
	account.value = token.Value
	account.digest = digest
	account.expires = time.Now().Add(time.Duration(min(3600, token.Expires)-60) * time.Second)
	return token.Value, nil
}

func (c *Client) get(ctx context.Context, s Store, account *access, token, path string, out any) error {
	origin := "https://sellingpartnerapi-" + markets[s.MarketplaceID].region + ".amazon.com"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+path, nil)
	if err != nil {
		return ErrOffline
	}
	req.Header.Set("X-Amz-Access-Token", token)
	req.Header.Set("X-Amz-Date", time.Now().UTC().Format("20060102T150405Z"))
	req.Header.Set("Accept", "application/json, application/hal+json")
	err = c.do(req, out)
	if err == ErrAccess {
		account.mu.Lock()
		if token == account.value {
			account.value = ""
		}
		account.mu.Unlock()
	}
	return err
}

var asinPattern = regexp.MustCompile(`^[A-Z0-9]{10}$`)
var fulfillmentStates = []string{"PENDING_AVAILABILITY", "PENDING", "UNSHIPPED", "PARTIALLY_SHIPPED", "SHIPPED", "CANCELLED", "UNFULFILLABLE"}
var permittedLabels = []string{"confirmCustomizationDetails", "confirmDeliveryDetails", "legalDisclosure", "confirmOrderDetails", "confirmServiceDetails", "warranty", "digitalAccessKey", "unexpectedProblem", "invoice"}

func project(s Store, cd Candidate, p orderResponse) (Summary, error) {
	order := p.Order
	if cd.State() != "unique" || order.ID != cd.order || order.Channel.Market != s.MarketplaceID || order.Channel.Name != "AMAZON" {
		return Summary{}, ErrScope
	}
	out := Summary{Site: s.View().Site, Mode: s.Mode, NumberSuffix: cd.Suffix(), Status: "UNKNOWN", FulfilledBy: "UNKNOWN", ASINs: []string{}, ActionState: "off", Actions: []string{}}
	if slices.Contains(fulfillmentStates, order.Fulfillment.Status) {
		out.Status = order.Fulfillment.Status
	}
	switch order.Fulfillment.FulfilledBy {
	case "AMAZON", "MERCHANT":
		out.FulfilledBy = order.Fulfillment.FulfilledBy
	}
	for _, item := range order.Items {
		if item.Quantity < 0 || item.Quantity > 1000000 || out.Quantity > 10000000-item.Quantity {
			return Summary{}, ErrOffline
		}
		out.Quantity += item.Quantity
		asin := item.Product.ASIN
		if len(out.ASINs) < 5 && asinPattern.MatchString(asin) && !slices.Contains(out.ASINs, asin) {
			out.ASINs = append(out.ASINs, asin)
		}
	}
	return out, nil
}

func (c *Client) Lookup(ctx context.Context, tenant uint64, configPath string, s Store, cd Candidate) (Summary, error) {
	if cd.State() != "unique" {
		return Summary{}, ErrMismatch
	}
	if s.Mode == ModeDemo {
		return sampleOrder(s, cd)
	}
	if _, ok := markets[s.MarketplaceID]; !ok || s.Mode != ModeLive || tenant == 0 {
		return Summary{}, ErrConfig
	}
	cred, err := s.credentials(configPath)
	if err != nil {
		return Summary{}, err
	}
	return c.lookupOrder(ctx, tenant, s, cd, cred)
}

func (c *Client) lookupOrder(ctx context.Context, tenant uint64, s Store, cd Candidate, cred credentials) (Summary, error) {
	key := sellerKey(tenant, s)
	entry, _ := c.sessions.LoadOrStore(key, &access{limit: rate.NewLimiter(0.5, 2)})
	account := entry.(*access)
	if !account.limit.Allow() {
		return Summary{}, ErrLimited
	}
	token, err := c.session(ctx, account, cred)
	if err != nil {
		return Summary{}, err
	}
	var o orderResponse
	// Order ID is an extracted fixed-format value. Never request buyer,
	// recipient, payment data, shipment addresses or other optional groups.
	path := "/orders/2026-01-01/orders/" + cd.order + "?includedData=FULFILLMENT"
	if err = c.get(ctx, s, account, token, path, &o); err != nil {
		return Summary{}, err
	}
	out, err := project(s, cd, o)
	if err != nil || !s.IncludeActions {
		return out, err
	}
	var a actionResponse
	path = "/messaging/v1/orders/" + cd.order + "?marketplaceIds=" + url.QueryEscape(s.MarketplaceID)
	if err := c.get(ctx, s, account, token, path, &a); err != nil || a.Links.Actions == nil {
		out.ActionState = "unavailable"
		return out, nil
	}
	out.ActionState = "checked"
	for _, action := range a.Links.Actions {
		if slices.Contains(permittedLabels, action.Name) && !slices.Contains(out.Actions, action.Name) {
			out.Actions = append(out.Actions, action.Name)
		}
	}
	return out, nil
}

// Explicitly marked, fixed records, used only by loopback demo stores. An
// unknown example never falls through to a live account or fabricates a match.
func sampleOrder(s Store, cd Candidate) (Summary, error) {
	v := Summary{Mode: ModeDemo, Site: s.View().Site, NumberSuffix: cd.Suffix(), ActionState: "off", Actions: []string{}}
	switch {
	case s.SellerID == "DEMO_TRAIL" && v.Site == "US" && cd.order == "000-0000000-0001001":
		v.FulfilledBy = "MERCHANT"
		v.Status = "SHIPPED"
		v.Quantity = 1
		v.ASINs = []string{"B0DEMO1001"}
	case s.SellerID == "DEMO_LAMP" && v.Site == "UK" && cd.order == "000-0000000-0002002":
		v.FulfilledBy = "AMAZON"
		v.Status = "SHIPPED"
		v.Quantity = 2
		v.ASINs = []string{"B0DEMO2002"}
	default:
		return Summary{}, ErrMismatch
	}
	return v, nil
}
