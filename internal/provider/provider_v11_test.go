package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ImpulseHosting/terraform-provider-impulsemail/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

func TestV11ResourcesRegisteredAndClientCRUD(t *testing.T) {
	p := New("1.1.0")().(*ImpulseMailProvider)
	resources := p.Resources(context.Background())
	if len(resources) != 10 {
		t.Fatalf("expected 10 Terraform resources in v1.1.0, got %d", len(resources))
	}

	// Verify all 10 resource schemas build cleanly
	for _, fn := range resources {
		r := fn()
		var sResp resource.SchemaResponse
		r.Schema(context.Background(), resource.SchemaRequest{}, &sResp)
		if sResp.Diagnostics.HasError() {
			t.Fatalf("schema error: %v", sResp.Diagnostics)
		}
	}

	// Verify all 5 new v1.1 API client resource round-trips
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/v1/domains/acme.io/mtasts":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"domain": "acme.io", "mode": "enforce", "mx_patterns": []string{"aspmx.l.google.com"},
				"max_age": 604800, "policy_id": "2026122301", "hostname_status": "active", "ssl_status": "active",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/domains/acme.io/mtasts":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"domain": "acme.io", "mode": "enforce", "mx_patterns": []string{"aspmx.l.google.com"},
				"max_age": 604800, "policy_id": "2026122301", "hostname_status": "active", "ssl_status": "active",
			})
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/domains/acme.io/mtasts":
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/credentials":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": 42, "label": "CI Key", "kind": "api", "scope": "send", "key_prefix": "imk_live_abc", "secret": "imk_live_secret_123",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/credentials":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"credentials": []map[string]any{{"id": 42, "label": "CI Key", "kind": "api", "scope": "send", "key_prefix": "imk_live_abc"}},
			})
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/credentials/42":
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/layouts":
			_ = json.NewEncoder(w).Encode(map[string]any{"slug": "brand", "name": "Brand", "html": "<div>{{{@content}}}</div>"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/layouts":
			_ = json.NewEncoder(w).Encode(map[string]any{"layouts": []map[string]any{{"slug": "brand", "name": "Brand", "html": "<div>{{{@content}}}</div>"}}})
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/layouts/brand":
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/topics":
			_ = json.NewEncoder(w).Encode(map[string]any{"slug": "updates", "name": "Updates", "description": "News", "default_subscribed": true})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/topics":
			_ = json.NewEncoder(w).Encode(map[string]any{"topics": []map[string]any{{"slug": "updates", "name": "Updates", "description": "News", "default_subscribed": true}}})
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/topics/updates":
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/inbound":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 7, "domain": "in.acme.io", "pattern": "*", "webhook_url": "https://app.acme.io/in", "include_attachments": true, "strip_quotes": true, "signing_secret": "whsec_in_123"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/inbound":
			_ = json.NewEncoder(w).Encode(map[string]any{"routes": []map[string]any{{"id": 7, "domain": "in.acme.io", "pattern": "*", "webhook_url": "https://app.acme.io/in", "include_attachments": true, "strip_quotes": true}}})
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/inbound/7":
			w.WriteHeader(http.StatusOK)
		default:
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cl, err := client.New("imk_test_123456", srv.URL, "1.1.0")
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	ctx := context.Background()

	pol, err := cl.SaveMtaSts(ctx, "acme.io", "enforce", []string{"aspmx.l.google.com"}, 604800)
	if err != nil || pol.SSLStatus != "active" {
		t.Fatalf("SaveMtaSts failed: %+v %v", pol, err)
	}
	if _, err := cl.GetMtaSts(ctx, "acme.io"); err != nil {
		t.Fatalf("GetMtaSts: %v", err)
	}
	if err := cl.DeleteMtaSts(ctx, "acme.io"); err != nil {
		t.Fatalf("DeleteMtaSts: %v", err)
	}

	cred, err := cl.CreateCredential(ctx, "CI Key", "api", "send", []string{"acme.io"}, []string{"203.0.113.10/32"})
	if err != nil || cred.ID != 42 || cred.Secret != "imk_live_secret_123" {
		t.Fatalf("CreateCredential failed: %+v %v", cred, err)
	}
	if _, err := cl.GetCredential(ctx, 42); err != nil {
		t.Fatalf("GetCredential: %v", err)
	}
	if err := cl.DeleteCredential(ctx, 42); err != nil {
		t.Fatalf("DeleteCredential: %v", err)
	}

	if _, err := cl.SaveLayout(ctx, "brand", "Brand", "<div>{{{@content}}}</div>", ""); err != nil {
		t.Fatalf("SaveLayout: %v", err)
	}
	if _, err := cl.GetLayout(ctx, "brand"); err != nil {
		t.Fatalf("GetLayout: %v", err)
	}
	if err := cl.DeleteLayout(ctx, "brand"); err != nil {
		t.Fatalf("DeleteLayout: %v", err)
	}

	if _, err := cl.SaveTopic(ctx, "updates", "Updates", "News", true); err != nil {
		t.Fatalf("SaveTopic: %v", err)
	}
	if _, err := cl.GetTopic(ctx, "updates"); err != nil {
		t.Fatalf("GetTopic: %v", err)
	}
	if err := cl.DeleteTopic(ctx, "updates"); err != nil {
		t.Fatalf("DeleteTopic: %v", err)
	}

	rt, err := cl.CreateInboundRoute(ctx, "in.acme.io", "*", "https://app.acme.io/in", true, true)
	if err != nil || rt.ID != 7 || rt.SigningSecret != "whsec_in_123" {
		t.Fatalf("CreateInboundRoute failed: %+v %v", rt, err)
	}
	if _, err := cl.GetInboundRoute(ctx, 7); err != nil {
		t.Fatalf("GetInboundRoute: %v", err)
	}
	if err := cl.DeleteInboundRoute(ctx, 7); err != nil {
		t.Fatalf("DeleteInboundRoute: %v", err)
	}
}
