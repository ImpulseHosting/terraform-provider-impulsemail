package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const DefaultBaseURL = "https://api.impulsemail.io"

var ErrNotFound = errors.New("resource not found")

type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("impulsemail API HTTP %d: %s", e.Status, e.Message)
}

type Client struct {
	// apiKey is stored behind a closure so reflection-based formatting can never reveal it.
	apiKey     func() string
	BaseURL    string
	HTTPClient *http.Client
	UserAgent  string
}

// String redacts apiKey when formatted with %s or %v.
func (c Client) String() string {
	return fmt.Sprintf("client.Client{BaseURL:%q, apiKey:\"[REDACTED]\"}", c.BaseURL)
}

// GoString redacts apiKey when formatted with %#v.
func (c Client) GoString() string {
	return fmt.Sprintf("client.Client{BaseURL:%q, apiKey:\"[REDACTED]\"}", c.BaseURL)
}

func validateBaseURL(raw string) (string, error) {
	clean := strings.TrimSpace(raw)
	if clean == "" {
		clean = DefaultBaseURL
	}
	clean = strings.TrimRight(clean, "/")
	clean = strings.TrimSuffix(clean, "/v1")
	clean = strings.TrimRight(clean, "/")

	parsed, err := url.Parse(clean)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("invalid base_url %q", clean)
	}
	scheme := strings.ToLower(parsed.Scheme)
	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return "", fmt.Errorf("invalid base_url %q: missing host", clean)
	}
	isLoopback := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if scheme != "https" {
		if !(scheme == "http" && isLoopback) {
			return "", fmt.Errorf("base_url must use https:// for non-loopback hosts (got %q)", clean)
		}
	}
	return clean, nil
}

func New(apiKey, baseURL, version string) (*Client, error) {
	cleanBase, err := validateBaseURL(baseURL)
	if err != nil {
		return nil, err
	}

	ua := "terraform-provider-impulsemail"
	if version != "" {
		ua += "/" + version
	}
	secret := strings.TrimSpace(apiKey)
	return &Client{
		apiKey:  func() string { return secret },
		BaseURL: cleanBase,
		HTTPClient: &http.Client{
			Timeout: 25 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return errors.New("impulsemail API client refuses HTTP redirects to prevent credential leakage")
			},
		},
		UserAgent: ua,
	}, nil
}

func safeSegment(v string) (string, error) {
	clean := strings.TrimSpace(v)
	if clean == "" || len(clean) > 254 || strings.Contains(clean, "..") || strings.ContainsAny(clean, "/\\") {
		return "", fmt.Errorf("invalid resource identifier %q", v)
	}
	return url.PathEscape(clean), nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, reqBody any, out any) error {
	key := ""
	if c.apiKey != nil {
		key = c.apiKey()
	}
	if key == "" {
		return errors.New("ImpulseMail api_key is required (set api_key or IMPULSEMAIL_API_KEY)")
	}
	var bodyReader io.Reader
	if reqBody != nil {
		b, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.UserAgent)
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var ep struct {
			Error   string `json:"error"`
			Detail  string `json:"detail"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(raw, &ep)
		msg := ep.Detail
		if msg == "" {
			msg = ep.Error
		}
		if msg == "" {
			msg = ep.Message
		}
		if msg == "" {
			msg = strings.TrimSpace(string(raw))
		}
		return &APIError{Status: resp.StatusCode, Message: msg}
	}
	if out != nil && len(raw) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}

// ── Domains ────────────────────────────────────────────────────────────────

type Domain struct {
	Domain          string          `json:"domain"`
	DomainUID       string          `json:"domain_uid"`
	Status          string          `json:"status"`
	Verified        bool            `json:"verified"`
	IsDefault       bool            `json:"is_default"`
	DKIMSelector    string          `json:"dkim_selector"`
	DKIMStatus      string          `json:"dkim_status"`
	RPStatus        string          `json:"rp_status"`
	VerifyTXTStatus string          `json:"verify_txt_status"`
	DMARCFound      bool            `json:"dmarc_found"`
	DMARCPolicy     string          `json:"dmarc_policy"`
	ListUnsubMode   string          `json:"list_unsub_mode"`
	DNSRecords      json.RawMessage `json:"dns_records,omitempty"`
}

func (c *Client) ListDomains(ctx context.Context) ([]Domain, error) {
	var out struct {
		Domains []Domain `json:"domains"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/v1/domains", nil, &out); err != nil {
		return nil, err
	}
	return out.Domains, nil
}

func (c *Client) GetDomain(ctx context.Context, domain string) (*Domain, error) {
	seg, err := safeSegment(strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), ".")))
	if err != nil {
		return nil, err
	}
	var out Domain
	if err := c.doJSON(ctx, http.MethodGet, "/v1/domains/"+seg, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) CreateDomain(ctx context.Context, domain, listUnsubMode string) (*Domain, error) {
	payload := map[string]any{"domain": domain}
	if listUnsubMode != "" {
		payload["list_unsub_mode"] = listUnsubMode
	}
	var out Domain
	if err := c.doJSON(ctx, http.MethodPost, "/v1/domains", payload, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) UpdateDomain(ctx context.Context, domain string, listUnsubMode *string, isDefault *bool) (*Domain, error) {
	seg, err := safeSegment(strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), ".")))
	if err != nil {
		return nil, err
	}
	payload := map[string]any{}
	if listUnsubMode != nil {
		payload["list_unsub_mode"] = *listUnsubMode
	}
	if isDefault != nil {
		payload["is_default"] = *isDefault
	}
	var out Domain
	if err := c.doJSON(ctx, http.MethodPatch, "/v1/domains/"+seg, payload, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeleteDomain(ctx context.Context, domain string) error {
	seg, err := safeSegment(strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), ".")))
	if err != nil {
		return err
	}
	return c.doJSON(ctx, http.MethodDelete, "/v1/domains/"+seg, nil, nil)
}

// ── Webhooks ───────────────────────────────────────────────────────────────

type Webhook struct {
	ID                  int64    `json:"id"`
	URL                 string   `json:"url"`
	Events              []string `json:"events"`
	Status              string   `json:"status"`
	Secret              string   `json:"secret,omitempty"`
	ConsecutiveFailures int64    `json:"consecutive_failures"`
}

func (c *Client) GetWebhook(ctx context.Context, id int64) (*Webhook, error) {
	var out Webhook
	if err := c.doJSON(ctx, http.MethodGet, fmt.Sprintf("/v1/webhooks/%d", id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) CreateWebhook(ctx context.Context, hookURL string, events []string) (*Webhook, error) {
	var out Webhook
	if err := c.doJSON(ctx, http.MethodPost, "/v1/webhooks", map[string]any{
		"url":    hookURL,
		"events": events,
	}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) UpdateWebhook(ctx context.Context, id int64, hookURL string, events []string) (*Webhook, error) {
	var out Webhook
	if err := c.doJSON(ctx, http.MethodPatch, fmt.Sprintf("/v1/webhooks/%d", id), map[string]any{
		"url":    hookURL,
		"events": events,
	}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeleteWebhook(ctx context.Context, id int64) error {
	return c.doJSON(ctx, http.MethodDelete, fmt.Sprintf("/v1/webhooks/%d", id), nil, nil)
}

// ── Templates ──────────────────────────────────────────────────────────────

type Template struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Subject   string `json:"subject"`
	HTML      string `json:"html"`
	Text      string `json:"text"`
	UpdatedAt string `json:"updated_at"`
}

func (c *Client) GetTemplate(ctx context.Context, slug string) (*Template, error) {
	seg, err := safeSegment(slug)
	if err != nil {
		return nil, err
	}
	var out Template
	if err := c.doJSON(ctx, http.MethodGet, "/v1/templates/"+seg, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) SaveTemplate(ctx context.Context, tpl Template) (*Template, error) {
	var out Template
	if err := c.doJSON(ctx, http.MethodPost, "/v1/templates", map[string]any{
		"slug":    tpl.Slug,
		"name":    tpl.Name,
		"subject": tpl.Subject,
		"html":    tpl.HTML,
		"text":    tpl.Text,
	}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeleteTemplate(ctx context.Context, slug string) error {
	seg, err := safeSegment(slug)
	if err != nil {
		return err
	}
	return c.doJSON(ctx, http.MethodDelete, "/v1/templates/"+seg, nil, nil)
}

// ── Suppressions ───────────────────────────────────────────────────────────

type Suppression struct {
	Email     string `json:"email"`
	Kind      string `json:"kind"`
	Reason    string `json:"reason"`
	TS        string `json:"ts,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
}

func normalizeSuppression(s *Suppression) {
	if s.Reason == "" && s.Kind != "" {
		s.Reason = s.Kind
	}
	if s.Kind == "" && s.Reason != "" {
		s.Kind = s.Reason
	}
	if s.CreatedAt == "" && s.TS != "" {
		s.CreatedAt = s.TS
	}
	if s.TS == "" && s.CreatedAt != "" {
		s.TS = s.CreatedAt
	}
}

func parseCursor(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ""
	}
	if strings.HasPrefix(trimmed, "\"") {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return ""
		}
		s = strings.TrimSpace(s)
		if s == "" || s == "0" {
			return ""
		}
		return s
	}
	var n int64
	if err := json.Unmarshal(raw, &n); err == nil && n > 0 {
		return strconv.FormatInt(n, 10)
	}
	return ""
}

func (c *Client) FindSuppression(ctx context.Context, email string) (*Suppression, error) {
	clean := strings.ToLower(strings.TrimSpace(email))
	cursor := ""
	seenCursors := map[string]bool{}

	for page := 0; page < 200; page++ {
		q := url.Values{}
		q.Set("limit", "500")
		q.Set("search", clean)
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		var out struct {
			Suppressions []Suppression   `json:"suppressions"`
			Items        []Suppression   `json:"items"`
			Cursor       json.RawMessage `json:"cursor"`
			Total        int             `json:"total"`
		}
		if err := c.doJSON(ctx, http.MethodGet, "/v1/suppressions?"+q.Encode(), nil, &out); err != nil {
			return nil, err
		}
		list := out.Suppressions
		if len(list) == 0 {
			list = out.Items
		}
		for i := range list {
			if strings.EqualFold(strings.TrimSpace(list[i].Email), clean) {
				s := list[i]
				normalizeSuppression(&s)
				return &s, nil
			}
		}
		nextCursor := parseCursor(out.Cursor)
		if nextCursor == "" || seenCursors[nextCursor] {
			break
		}
		seenCursors[nextCursor] = true
		cursor = nextCursor
	}
	return nil, ErrNotFound
}

func (c *Client) AddSuppression(ctx context.Context, email, reason string) error {
	if reason == "" {
		reason = "manual"
	}
	return c.doJSON(ctx, http.MethodPost, "/v1/suppressions", map[string]any{
		"email":  strings.ToLower(strings.TrimSpace(email)),
		"reason": reason,
	}, nil)
}

func (c *Client) RemoveSuppression(ctx context.Context, email string) error {
	seg, err := safeSegment(strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		return err
	}
	return c.doJSON(ctx, http.MethodDelete, "/v1/suppressions/"+seg, nil, nil)
}

// ── Tracking Settings ──────────────────────────────────────────────────────

type TrackingDNSRecord struct {
	Type  string `json:"type"`
	Host  string `json:"host"`
	Value string `json:"value"`
}

type TrackingSettings struct {
	TrackOpens            bool               `json:"track_opens"`
	TrackClicks           bool               `json:"track_clicks"`
	TrackingDomain        *string            `json:"tracking_domain"`
	CustomTrackingAllowed bool               `json:"custom_tracking_allowed"`
	CNAMETarget           *string            `json:"cname_target"`
	HostnameStatus        *string            `json:"hostname_status"`
	SSLStatus             *string            `json:"ssl_status"`
	DNSRecord             *TrackingDNSRecord `json:"dns_record"`
}

func (c *Client) GetTrackingSettings(ctx context.Context) (*TrackingSettings, error) {
	var out TrackingSettings
	if err := c.doJSON(ctx, http.MethodGet, "/v1/settings/tracking", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) UpdateTrackingSettings(ctx context.Context, trackOpens, trackClicks bool, trackingDomain string) (*TrackingSettings, error) {
	payload := map[string]any{
		"track_opens":     trackOpens,
		"track_clicks":    trackClicks,
		"tracking_domain": strings.ToLower(strings.TrimSuffix(strings.TrimSpace(trackingDomain), ".")),
	}
	var out TrackingSettings
	if err := c.doJSON(ctx, http.MethodPut, "/v1/settings/tracking", payload, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ── DMARC Reports ──────────────────────────────────────────────────────────

type DMARCReportsResponse struct {
	TotalReports int64 `json:"total_reports"`
	Summary      struct {
		TotalMessages int64    `json:"total_messages"`
		PassCount     int64    `json:"pass_count"`
		FailCount     int64    `json:"fail_count"`
		PassRate      *float64 `json:"pass_rate"`
		DKIMPassRate  *float64 `json:"dkim_pass_rate"`
		SPFPassRate   *float64 `json:"spf_pass_rate"`
		Domains       []string `json:"domains"`
	} `json:"summary"`
}

func (c *Client) GetDMARCReports(ctx context.Context, domain string, limit int64) (*DMARCReportsResponse, error) {
	if limit <= 0 {
		limit = 30
	}
	q := url.Values{}
	q.Set("limit", fmt.Sprintf("%d", limit))
	if strings.TrimSpace(domain) != "" {
		q.Set("domain", strings.ToLower(strings.TrimSpace(domain)))
	}
	var out DMARCReportsResponse
	if err := c.doJSON(ctx, http.MethodGet, "/v1/dmarc/reports?"+q.Encode(), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
