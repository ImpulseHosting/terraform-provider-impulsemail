package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ImpulseHosting/terraform-provider-impulsemail/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/provider"
)

func TestProviderRegistersResourcesAndDataSources(t *testing.T) {
	p := New("test")()
	var metaResp provider.MetadataResponse
	p.Metadata(context.Background(), provider.MetadataRequest{}, &metaResp)
	if metaResp.TypeName != "impulsemail" {
		t.Fatalf("expected provider type name impulsemail, got %q", metaResp.TypeName)
	}
	if got := len(p.Resources(context.Background())); got != 4 {
		t.Fatalf("expected 4 resources, got %d", got)
	}
	if got := len(p.DataSources(context.Background())); got != 2 {
		t.Fatalf("expected 2 data sources, got %d", got)
	}
}

func TestClientFullCrudRoundtrip(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/domains", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer imk_test_key" {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodGet {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"domains": []map[string]any{{"domain": "acme.example", "domain_uid": "dom_1", "status": "verified", "verified": true, "list_unsub_mode": "oneclick"}},
			})
			return
		}
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"domain": "acme.example", "domain_uid": "dom_1", "status": "pending_dns", "verified": false, "list_unsub_mode": "oneclick", "dkim_selector": "im",
			})
		}
	})
	mux.HandleFunc("/v1/domains/acme.example", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodPatch:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"domain": "acme.example", "domain_uid": "dom_1", "status": "verified", "verified": true, "list_unsub_mode": "mailto",
			})
		case http.MethodDelete:
			_ = json.NewEncoder(w).Encode(map[string]any{"domain": "acme.example", "deleted": true})
		}
	})
	mux.HandleFunc("/v1/webhooks", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": 12, "url": "https://hooks.acme.example/mail", "events": []string{"delivered", "bounced"}, "status": "active", "secret": "whs_secret_1",
		})
	})
	mux.HandleFunc("/v1/webhooks/12", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodPatch:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": 12, "url": "https://hooks.acme.example/mail", "events": []string{"bounced"}, "status": "active",
			})
		case http.MethodDelete:
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 12, "deleted": true})
		}
	})
	mux.HandleFunc("/v1/templates", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"slug": "welcome", "name": "Welcome", "subject": "Hi", "html": "<p>Hi</p>", "text": "Hi", "updated_at": "2026-12-07T00:00:00Z",
		})
	})
	mux.HandleFunc("/v1/templates/welcome", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			_ = json.NewEncoder(w).Encode(map[string]any{"slug": "welcome", "deleted": true})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"slug": "welcome", "name": "Welcome", "subject": "Hi", "html": "<p>Hi</p>", "text": "Hi",
		})
	})
	mux.HandleFunc("/v1/suppressions", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"suppressions": []map[string]any{{"email": "blocked@example.com", "reason": "manual"}},
		})
	})
	mux.HandleFunc("/v1/suppressions/blocked@example.com", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"deleted": true})
	})
	mux.HandleFunc("/v1/dmarc/reports", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"total_reports": 4,
			"summary":       map[string]any{"total_messages": 120, "pass_rate": 99.2, "dkim_pass_rate": 100.0, "spf_pass_rate": 99.2},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	cl := client.New("imk_test_key", srv.URL, "test")
	ctx := context.Background()

	dom, err := cl.CreateDomain(ctx, "acme.example", "oneclick")
	if err != nil || dom.Domain != "acme.example" {
		t.Fatalf("CreateDomain failed: %v", err)
	}
	mode := "mailto"
	dom, err = cl.UpdateDomain(ctx, "acme.example", &mode, nil)
	if err != nil || dom.ListUnsubMode != "mailto" {
		t.Fatalf("UpdateDomain failed: %v", err)
	}
	if err := cl.DeleteDomain(ctx, "acme.example"); err != nil {
		t.Fatalf("DeleteDomain failed: %v", err)
	}

	hook, err := cl.CreateWebhook(ctx, "https://hooks.acme.example/mail", []string{"delivered", "bounced"})
	if err != nil || hook.ID != 12 || hook.Secret != "whs_secret_1" {
		t.Fatalf("CreateWebhook failed: %v", err)
	}
	if err := cl.DeleteWebhook(ctx, 12); err != nil {
		t.Fatalf("DeleteWebhook failed: %v", err)
	}

	tpl, err := cl.SaveTemplate(ctx, client.Template{Slug: "welcome", Name: "Welcome", Subject: "Hi", HTML: "<p>Hi</p>", Text: "Hi"})
	if err != nil || tpl.Slug != "welcome" {
		t.Fatalf("SaveTemplate failed: %v", err)
	}
	if err := cl.DeleteTemplate(ctx, "welcome"); err != nil {
		t.Fatalf("DeleteTemplate failed: %v", err)
	}

	if err := cl.AddSuppression(ctx, "blocked@example.com", "manual"); err != nil {
		t.Fatalf("AddSuppression failed: %v", err)
	}
	sup, err := cl.FindSuppression(ctx, "blocked@example.com")
	if err != nil || sup.Email != "blocked@example.com" {
		t.Fatalf("FindSuppression failed: %v", err)
	}
	if err := cl.RemoveSuppression(ctx, "blocked@example.com"); err != nil {
		t.Fatalf("RemoveSuppression failed: %v", err)
	}

	dmarc, err := cl.GetDMARCReports(ctx, "acme.example", 10)
	if err != nil || dmarc.TotalReports != 4 || dmarc.Summary.TotalMessages != 120 {
		t.Fatalf("GetDMARCReports failed: %v", err)
	}
}
