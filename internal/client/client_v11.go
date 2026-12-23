package client

import (
	"context"
	"net/http"
	"strconv"
	"strings"
)

// ── Hosted MTA-STS (RFC 8461) ──────────────────────────────────────────────

type MtaStsPolicy struct {
	Domain         string   `json:"domain"`
	Mode           string   `json:"mode"`
	MXPatterns     []string `json:"mx_patterns"`
	MaxAge         int64    `json:"max_age"`
	PolicyID       string   `json:"policy_id"`
	HostnameStatus string   `json:"hostname_status"`
	SSLStatus      string   `json:"ssl_status"`
}

func (c *Client) GetMtaSts(ctx context.Context, domain string) (*MtaStsPolicy, error) {
	seg, err := safeSegment(strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), ".")))
	if err != nil {
		return nil, err
	}
	var out struct {
		Policy         *MtaStsPolicy `json:"policy"`
		Domain         string        `json:"domain"`
		Mode           string        `json:"mode"`
		MXPatterns     []string      `json:"mx_patterns"`
		MaxAge         int64         `json:"max_age"`
		PolicyID       string        `json:"policy_id"`
		HostnameStatus string        `json:"hostname_status"`
		SSLStatus      string        `json:"ssl_status"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/v1/domains/"+seg+"/mtasts", nil, &out); err != nil {
		return nil, err
	}
	if out.Policy != nil {
		if out.Policy.Domain == "" {
			out.Policy.Domain = domain
		}
		if out.Policy.HostnameStatus == "" {
			out.Policy.HostnameStatus = out.HostnameStatus
		}
		if out.Policy.SSLStatus == "" {
			out.Policy.SSLStatus = out.SSLStatus
		}
		return out.Policy, nil
	}
	if out.Mode == "" {
		return nil, ErrNotFound
	}
	return &MtaStsPolicy{
		Domain:         domain,
		Mode:           out.Mode,
		MXPatterns:     out.MXPatterns,
		MaxAge:         out.MaxAge,
		PolicyID:       out.PolicyID,
		HostnameStatus: out.HostnameStatus,
		SSLStatus:      out.SSLStatus,
	}, nil
}

func (c *Client) SaveMtaSts(ctx context.Context, domain, mode string, mxPatterns []string, maxAge int64) (*MtaStsPolicy, error) {
	seg, err := safeSegment(strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), ".")))
	if err != nil {
		return nil, err
	}
	payload := map[string]any{
		"mode":        mode,
		"mx_patterns": mxPatterns,
		"max_age":     maxAge,
	}
	var out struct {
		Policy         *MtaStsPolicy `json:"policy"`
		Mode           string        `json:"mode"`
		MXPatterns     []string      `json:"mx_patterns"`
		MaxAge         int64         `json:"max_age"`
		PolicyID       string        `json:"policy_id"`
		HostnameStatus string        `json:"hostname_status"`
		SSLStatus      string        `json:"ssl_status"`
	}
	if err := c.doJSON(ctx, http.MethodPut, "/v1/domains/"+seg+"/mtasts", payload, &out); err != nil {
		return nil, err
	}
	if out.Policy != nil {
		if out.Policy.Domain == "" {
			out.Policy.Domain = domain
		}
		return out.Policy, nil
	}
	return &MtaStsPolicy{
		Domain:         domain,
		Mode:           mode,
		MXPatterns:     mxPatterns,
		MaxAge:         maxAge,
		PolicyID:       out.PolicyID,
		HostnameStatus: out.HostnameStatus,
		SSLStatus:      out.SSLStatus,
	}, nil
}

func (c *Client) DeleteMtaSts(ctx context.Context, domain string) error {
	seg, err := safeSegment(strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), ".")))
	if err != nil {
		return err
	}
	return c.doJSON(ctx, http.MethodDelete, "/v1/domains/"+seg+"/mtasts", nil, nil)
}

// ── Credentials (API keys & SMTP logins) ───────────────────────────────────

type Credential struct {
	ID             int64    `json:"id"`
	Label          string   `json:"label"`
	Kind           string   `json:"kind"`
	Scope          string   `json:"scope"`
	Username       string   `json:"username"`
	KeyPrefix      string   `json:"key_prefix"`
	Secret         string   `json:"secret,omitempty"`
	APIKey         string   `json:"api_key,omitempty"`
	Password       string   `json:"password,omitempty"`
	AllowedDomains []string `json:"allowed_domains"`
	AllowedIPs     []string `json:"allowed_ips"`
}

func (c *Client) ListCredentials(ctx context.Context) ([]Credential, error) {
	var out struct {
		Credentials []Credential `json:"credentials"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/v1/credentials", nil, &out); err != nil {
		return nil, err
	}
	return out.Credentials, nil
}

func (c *Client) GetCredential(ctx context.Context, id int64) (*Credential, error) {
	list, err := c.ListCredentials(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, ErrNotFound
}

func (c *Client) CreateCredential(ctx context.Context, label, kind, scope string, allowedDomains, allowedIPs []string) (*Credential, error) {
	payload := map[string]any{
		"label": label,
		"kind":  kind,
		"scope": scope,
	}
	if len(allowedDomains) > 0 {
		payload["allowed_domains"] = allowedDomains
	}
	if len(allowedIPs) > 0 {
		payload["allowed_ips"] = allowedIPs
	}
	var out struct {
		Credential *Credential `json:"credential"`
		ID         int64       `json:"id"`
		Label      string      `json:"label"`
		Kind       string      `json:"kind"`
		Scope      string      `json:"scope"`
		Username   string      `json:"username"`
		KeyPrefix  string      `json:"key_prefix"`
		Secret     string      `json:"secret"`
		APIKey     string      `json:"api_key"`
		Password   string      `json:"password"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/v1/credentials", payload, &out); err != nil {
		return nil, err
	}
	if out.Credential != nil {
		return out.Credential, nil
	}
	sec := out.Secret
	if sec == "" {
		sec = out.APIKey
	}
	if sec == "" {
		sec = out.Password
	}
	return &Credential{
		ID:             out.ID,
		Label:          label,
		Kind:           kind,
		Scope:          scope,
		Username:       out.Username,
		KeyPrefix:      out.KeyPrefix,
		Secret:         sec,
		AllowedDomains: allowedDomains,
		AllowedIPs:     allowedIPs,
	}, nil
}

func (c *Client) DeleteCredential(ctx context.Context, id int64) error {
	return c.doJSON(ctx, http.MethodDelete, "/v1/credentials/"+strconv.FormatInt(id, 10), nil, nil)
}

// ── Master Layouts ─────────────────────────────────────────────────────────

type Layout struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	HTML string `json:"html"`
	Text string `json:"text"`
}

func (c *Client) GetLayout(ctx context.Context, slug string) (*Layout, error) {
	var out struct {
		Layouts []Layout `json:"layouts"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/v1/layouts", nil, &out); err != nil {
		return nil, err
	}
	for i := range out.Layouts {
		if out.Layouts[i].Slug == slug {
			return &out.Layouts[i], nil
		}
	}
	return nil, ErrNotFound
}

func (c *Client) SaveLayout(ctx context.Context, slug, name, html, text string) (*Layout, error) {
	payload := map[string]any{
		"slug": slug,
		"name": name,
		"html": html,
	}
	if text != "" {
		payload["text"] = text
	}
	var out Layout
	if err := c.doJSON(ctx, http.MethodPost, "/v1/layouts", payload, &out); err != nil {
		return nil, err
	}
	if out.Slug == "" {
		out.Slug = slug
	}
	if out.Name == "" {
		out.Name = name
	}
	if out.HTML == "" {
		out.HTML = html
	}
	if out.Text == "" {
		out.Text = text
	}
	return &out, nil
}

func (c *Client) DeleteLayout(ctx context.Context, slug string) error {
	seg, err := safeSegment(slug)
	if err != nil {
		return err
	}
	return c.doJSON(ctx, http.MethodDelete, "/v1/layouts/"+seg, nil, nil)
}

// ── Preference Center Topics ───────────────────────────────────────────────

type Topic struct {
	Slug              string `json:"slug"`
	Name              string `json:"name"`
	Description       string `json:"description"`
	DefaultSubscribed bool   `json:"default_subscribed"`
}

func (c *Client) GetTopic(ctx context.Context, slug string) (*Topic, error) {
	var out struct {
		Topics []Topic `json:"topics"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/v1/topics", nil, &out); err != nil {
		return nil, err
	}
	for i := range out.Topics {
		if out.Topics[i].Slug == slug {
			return &out.Topics[i], nil
		}
	}
	return nil, ErrNotFound
}

func (c *Client) SaveTopic(ctx context.Context, slug, name, description string, defaultSubscribed bool) (*Topic, error) {
	payload := map[string]any{
		"slug":               slug,
		"name":               name,
		"description":        description,
		"default_subscribed": defaultSubscribed,
	}
	var out Topic
	if err := c.doJSON(ctx, http.MethodPost, "/v1/topics", payload, &out); err != nil {
		return nil, err
	}
	if out.Slug == "" {
		out.Slug = slug
	}
	if out.Name == "" {
		out.Name = name
	}
	return &out, nil
}

func (c *Client) DeleteTopic(ctx context.Context, slug string) error {
	seg, err := safeSegment(slug)
	if err != nil {
		return err
	}
	return c.doJSON(ctx, http.MethodDelete, "/v1/topics/"+seg, nil, nil)
}

// ── Inbound Email Routes ───────────────────────────────────────────────────

type InboundRoute struct {
	ID                 int64  `json:"id"`
	Domain             string `json:"domain"`
	Pattern            string `json:"pattern"`
	WebhookURL         string `json:"webhook_url"`
	IncludeAttachments bool   `json:"include_attachments"`
	StripQuotes        bool   `json:"strip_quotes"`
	SigningSecret      string `json:"signing_secret,omitempty"`
}

func (c *Client) GetInboundRoute(ctx context.Context, id int64) (*InboundRoute, error) {
	var out struct {
		Routes []InboundRoute `json:"routes"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/v1/inbound", nil, &out); err != nil {
		return nil, err
	}
	for i := range out.Routes {
		if out.Routes[i].ID == id {
			return &out.Routes[i], nil
		}
	}
	return nil, ErrNotFound
}

func (c *Client) CreateInboundRoute(ctx context.Context, domain, pattern, webhookURL string, includeAttachments, stripQuotes bool) (*InboundRoute, error) {
	payload := map[string]any{
		"domain":              domain,
		"pattern":             pattern,
		"webhook_url":         webhookURL,
		"include_attachments": includeAttachments,
		"strip_quotes":        stripQuotes,
	}
	var out struct {
		Route              *InboundRoute `json:"route"`
		ID                 int64         `json:"id"`
		Domain             string        `json:"domain"`
		Pattern            string        `json:"pattern"`
		WebhookURL         string        `json:"webhook_url"`
		IncludeAttachments bool          `json:"include_attachments"`
		StripQuotes        bool          `json:"strip_quotes"`
		SigningSecret      string        `json:"signing_secret"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/v1/inbound", payload, &out); err != nil {
		return nil, err
	}
	if out.Route != nil {
		return out.Route, nil
	}
	return &InboundRoute{
		ID:                 out.ID,
		Domain:             domain,
		Pattern:            pattern,
		WebhookURL:         webhookURL,
		IncludeAttachments: includeAttachments,
		StripQuotes:        stripQuotes,
		SigningSecret:      out.SigningSecret,
	}, nil
}

func (c *Client) DeleteInboundRoute(ctx context.Context, id int64) error {
	return c.doJSON(ctx, http.MethodDelete, "/v1/inbound/"+strconv.FormatInt(id, 10), nil, nil)
}
