package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ImpulseHosting/terraform-provider-impulsemail/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestProviderRegistersResourcesAndDataSources(t *testing.T) {
	p := New("test")()
	var metaResp provider.MetadataResponse
	p.Metadata(context.Background(), provider.MetadataRequest{}, &metaResp)
	if metaResp.TypeName != "impulsemail" {
		t.Fatalf("expected provider type name impulsemail, got %q", metaResp.TypeName)
	}
	if got := len(p.Resources(context.Background())); got != 10 {
		t.Fatalf("expected 10 resources, got %d", got)
	}
	if got := len(p.DataSources(context.Background())); got != 2 {
		t.Fatalf("expected 2 data sources, got %d", got)
	}
}

func TestClientHardeningBaseURLRedirectsAndRedaction(t *testing.T) {
	// Reject non-loopback HTTP
	if _, err := client.New("imk_secret_123", "http://api.example.com", "test"); err == nil {
		t.Fatalf("expected non-loopback http:// base_url to be rejected")
	}
	// Allow loopback HTTP
	for _, u := range []string{"http://localhost:8080", "http://127.0.0.1:8080", "http://[::1]:8080", "https://api.example.com/v1"} {
		cl, err := client.New("imk_secret_123", u, "test")
		if err != nil {
			t.Fatalf("expected %q to be allowed, got error: %v", u, err)
		}
		// Ensure apiKey is redacted in %s, %v, %#v
		for _, formatted := range []string{fmt.Sprintf("%s", cl), fmt.Sprintf("%v", *cl), fmt.Sprintf("%#v", cl)} {
			if strings.Contains(formatted, "imk_secret_123") {
				t.Fatalf("apiKey leaked in formatted output: %s", formatted)
			}
		}
	}

	// Refuse HTTP redirects
	redirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://attacker.example/steal", http.StatusFound)
	}))
	defer redirSrv.Close()

	cl, err := client.New("imk_secret_123", redirSrv.URL, "test")
	if err != nil {
		t.Fatalf("unexpected client.New error: %v", err)
	}
	if _, err := cl.ListDomains(context.Background()); err == nil || !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("expected redirect refusal error, got: %v", err)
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
				"domains": []map[string]any{{
					"domain": "acme.example", "domain_uid": "dom_1", "status": "verified", "verified": true, "list_unsub_mode": "oneclick",
					"dns_records": map[string]any{"dkim": map[string]any{"type": "CNAME", "host": "im._domainkey.acme.example"}},
				}},
			})
			return
		}
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"domain": "acme.example", "domain_uid": "dom_1", "status": "pending_dns", "verified": false, "list_unsub_mode": "oneclick", "dkim_selector": "im",
				"dns_records": map[string]any{"dkim": map[string]any{"type": "CNAME"}, "ownership": map[string]any{"type": "TXT"}},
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
	// Real gateway suppression JSON shape: kind, ts, cursor (int/null), total — paginated across 2 pages!
	mux.HandleFunc("/v1/suppressions", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"email": "blocked@example.com", "kind": "manual"})
			return
		}
		cursor := r.URL.Query().Get("cursor")
		if cursor == "" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"suppressions": []map[string]any{
					{"email": "other+blocked@example.com", "kind": "bounce", "ts": "2026-12-10T01:00:00Z"},
				},
				"cursor": 500,
				"total":  2,
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"suppressions": []map[string]any{
				{"email": "blocked@example.com", "kind": "manual", "ts": "2026-12-10T02:00:00Z"},
			},
			"cursor": nil,
			"total":  2,
		})
	})
	mux.HandleFunc("/v1/suppressions/blocked@example.com", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"email": "blocked@example.com", "released": true})
	})
	mux.HandleFunc("/v1/settings/tracking", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"track_opens":             true,
			"track_clicks":            true,
			"tracking_domain":         "track.acme.example",
			"custom_tracking_allowed": true,
			"cname_target":            "trk.edge.example",
			"hostname_status":         "active",
			"ssl_status":              "active",
		})
	})
	mux.HandleFunc("/v1/dmarc/reports", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"total_reports": 4,
			"summary":       map[string]any{"total_messages": 120, "pass_rate": 99.2, "dkim_pass_rate": 100.0, "spf_pass_rate": 99.2},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	cl, err := client.New("imk_test_key", srv.URL, "test")
	if err != nil {
		t.Fatalf("client.New failed: %v", err)
	}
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
	if err != nil || sup.Email != "blocked@example.com" || sup.Kind != "manual" || sup.Reason != "manual" || sup.TS != "2026-12-10T02:00:00Z" || sup.CreatedAt != "2026-12-10T02:00:00Z" {
		t.Fatalf("FindSuppression paginated gateway shape failed: sup=%+v err=%v", sup, err)
	}
	if err := cl.RemoveSuppression(ctx, "blocked@example.com"); err != nil {
		t.Fatalf("RemoveSuppression failed: %v", err)
	}

	ts, err := cl.UpdateTrackingSettings(ctx, true, true, "track.acme.example")
	if err != nil || !ts.TrackOpens || !ts.TrackClicks || ts.TrackingDomain == nil || *ts.TrackingDomain != "track.acme.example" {
		t.Fatalf("UpdateTrackingSettings failed: ts=%+v err=%v", ts, err)
	}

	dmarc, err := cl.GetDMARCReports(ctx, "acme.example", 10)
	if err != nil || dmarc.TotalReports != 4 || dmarc.Summary.TotalMessages != 120 {
		t.Fatalf("GetDMARCReports failed: %v", err)
	}
}

// ── Plugin Framework Lifecycle Unit Tests ──────────────────────────────────

func resourceSchema(ctx context.Context, r resource.Resource) rschema.Schema {
	var resp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &resp)
	return resp.Schema
}

func makePlan(t *testing.T, ctx context.Context, sc rschema.Schema, model any) tfsdk.Plan {
	t.Helper()
	p := tfsdk.Plan{Schema: sc}
	if diags := p.Set(ctx, model); diags.HasError() {
		t.Fatalf("plan.Set failed: %v", diags)
	}
	return p
}

func makeState(t *testing.T, ctx context.Context, sc rschema.Schema, model any) tfsdk.State {
	t.Helper()
	s := tfsdk.State{Schema: sc}
	if diags := s.Set(ctx, model); diags.HasError() {
		t.Fatalf("state.Set failed: %v", diags)
	}
	return s
}

func nullState(sc rschema.Schema) tfsdk.State {
	return tfsdk.State{
		Schema: sc,
		Raw:    tftypes.NewValue(sc.Type().TerraformType(context.Background()), nil),
	}
}

func configureResource(t *testing.T, ctx context.Context, r resource.Resource, cl *client.Client) {
	t.Helper()
	var resp resource.ConfigureResponse
	r.(resource.ResourceWithConfigure).Configure(ctx, resource.ConfigureRequest{ProviderData: cl}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Configure failed: %v", resp.Diagnostics)
	}
}

func TestDomainResourceLifecycleAndIsDefault(t *testing.T) {
	ctx := context.Background()
	var lastPatch map[string]any
	verified := false
	isDefault := false
	unsubMode := "oneclick"
	deleted := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/domains":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"domain": "acme.example", "domain_uid": "dom_1", "status": "pending_dns",
				"verified": false, "is_default": false, "dkim_selector": "im", "list_unsub_mode": unsubMode,
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/domains/acme.example":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"domain": "acme.example", "domain_uid": "dom_1", "status": "verified",
				"verified": verified, "is_default": isDefault, "dkim_selector": "im", "list_unsub_mode": unsubMode,
				"dns_records": map[string]any{"dkim": map[string]any{"type": "CNAME"}, "dmarc": map[string]any{"type": "TXT"}},
			})
		case r.Method == http.MethodPatch && r.URL.Path == "/v1/domains/acme.example":
			lastPatch = map[string]any{}
			_ = json.NewDecoder(r.Body).Decode(&lastPatch)
			if v, ok := lastPatch["is_default"].(bool); ok {
				isDefault = v
			}
			if v, ok := lastPatch["list_unsub_mode"].(string); ok {
				unsubMode = v
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"domain": "acme.example", "domain_uid": "dom_1", "status": "verified",
				"verified": verified, "is_default": isDefault, "dkim_selector": "im", "list_unsub_mode": unsubMode,
				"dns_records": map[string]any{"dkim": map[string]any{"type": "CNAME"}},
			})
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/domains/acme.example":
			deleted = true
			_ = json.NewEncoder(w).Encode(map[string]any{"deleted": true})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cl, err := client.New("imk_test_key", srv.URL, "test")
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	res := NewDomainResource().(*DomainResource)
	configureResource(t, ctx, res, cl)
	sc := resourceSchema(ctx, res)

	// 1. ModifyPlan & Create must reject is_default = true cleanly for a brand-new domain
	badPlan := makePlan(t, ctx, sc, domainResourceModel{
		Domain:        types.StringValue("acme.example"),
		ListUnsubMode: types.StringValue("oneclick"),
		IsDefault:     types.BoolValue(true),
	})
	var mpResp resource.ModifyPlanResponse
	mpResp.Plan = badPlan
	res.ModifyPlan(ctx, resource.ModifyPlanRequest{State: nullState(sc), Plan: badPlan}, &mpResp)
	if !mpResp.Diagnostics.HasError() {
		t.Fatalf("expected ModifyPlan error when creating domain with is_default = true")
	}

	var badCreateResp resource.CreateResponse
	badCreateResp.State = tfsdk.State{Schema: sc}
	res.Create(ctx, resource.CreateRequest{Plan: badPlan}, &badCreateResp)
	if !badCreateResp.Diagnostics.HasError() {
		t.Fatalf("expected Create error when creating domain with is_default = true")
	}

	// 2. Create with is_default = false succeeds and falls back empty dns_records_json to "{}"
	createPlan := makePlan(t, ctx, sc, domainResourceModel{
		Domain:        types.StringValue("acme.example"),
		ListUnsubMode: types.StringValue("oneclick"),
		IsDefault:     types.BoolValue(false),
	})
	var createResp resource.CreateResponse
	createResp.State = tfsdk.State{Schema: sc}
	res.Create(ctx, resource.CreateRequest{Plan: createPlan}, &createResp)
	if createResp.Diagnostics.HasError() {
		t.Fatalf("Create failed: %v", createResp.Diagnostics)
	}
	var createdModel domainResourceModel
	createResp.State.Get(ctx, &createdModel)
	if createdModel.DNSRecordsJSON.ValueString() != "{}" {
		t.Fatalf("expected empty dns_records_json fallback to be {}, got %q", createdModel.DNSRecordsJSON.ValueString())
	}

	// 3. Read refreshes verified status and object-map dns_records_json
	verified = true
	var readResp resource.ReadResponse
	readResp.State = createResp.State
	res.Read(ctx, resource.ReadRequest{State: createResp.State}, &readResp)
	if readResp.Diagnostics.HasError() {
		t.Fatalf("Read failed: %v", readResp.Diagnostics)
	}
	var readModel domainResourceModel
	readResp.State.Get(ctx, &readModel)
	if !readModel.Verified.ValueBool() || !strings.HasPrefix(readModel.DNSRecordsJSON.ValueString(), "{") {
		t.Fatalf("unexpected Read state: %+v", readModel)
	}

	// 4. Update false -> true sends is_default: true
	updTruePlan := makePlan(t, ctx, sc, domainResourceModel{
		ID:            types.StringValue("acme.example"),
		Domain:        types.StringValue("acme.example"),
		ListUnsubMode: types.StringValue("oneclick"),
		IsDefault:     types.BoolValue(true),
	})
	var updTrueResp resource.UpdateResponse
	updTrueResp.State = tfsdk.State{Schema: sc}
	res.Update(ctx, resource.UpdateRequest{State: readResp.State, Plan: updTruePlan}, &updTrueResp)
	if updTrueResp.Diagnostics.HasError() {
		t.Fatalf("Update(is_default=true) failed: %v", updTrueResp.Diagnostics)
	}
	if v, ok := lastPatch["is_default"].(bool); !ok || !v {
		t.Fatalf("expected PATCH is_default=true, got %+v", lastPatch)
	}

	// 5. Update true -> false sends is_default: false cleanly
	updFalsePlan := makePlan(t, ctx, sc, domainResourceModel{
		ID:            types.StringValue("acme.example"),
		Domain:        types.StringValue("acme.example"),
		ListUnsubMode: types.StringValue("mailto"),
		IsDefault:     types.BoolValue(false),
	})
	var updFalseResp resource.UpdateResponse
	updFalseResp.State = tfsdk.State{Schema: sc}
	res.Update(ctx, resource.UpdateRequest{State: updTrueResp.State, Plan: updFalsePlan}, &updFalseResp)
	if updFalseResp.Diagnostics.HasError() {
		t.Fatalf("Update(is_default=false) failed: %v", updFalseResp.Diagnostics)
	}
	if v, ok := lastPatch["is_default"].(bool); !ok || v {
		t.Fatalf("expected PATCH is_default=false, got %+v", lastPatch)
	}

	// 6. Delete
	var delResp resource.DeleteResponse
	res.Delete(ctx, resource.DeleteRequest{State: updFalseResp.State}, &delResp)
	if delResp.Diagnostics.HasError() || !deleted {
		t.Fatalf("Delete failed: diag=%v deleted=%v", delResp.Diagnostics, deleted)
	}
}

func TestSuppressionResourceLifecycleAndImport(t *testing.T) {
	ctx := context.Background()
	suppressed := map[string]map[string]any{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/suppressions":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			suppressed[body["email"]] = map[string]any{"email": body["email"], "kind": "manual", "ts": "2026-12-10T03:00:00Z"}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"email": body["email"], "kind": "manual"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/suppressions":
			if r.URL.Query().Get("cursor") == "" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"suppressions": []map[string]any{{"email": "a+blocked@example.com", "kind": "bounce", "ts": "2026-12-10T01:00:00Z"}},
					"cursor":       "500",
					"total":        2,
				})
				return
			}
			rows := []map[string]any{}
			for _, v := range suppressed {
				rows = append(rows, v)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"suppressions": rows, "cursor": nil, "total": len(rows) + 1})
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/v1/suppressions/"):
			email := strings.TrimPrefix(r.URL.Path, "/v1/suppressions/")
			delete(suppressed, email)
			_ = json.NewEncoder(w).Encode(map[string]any{"email": email, "released": true})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cl, _ := client.New("imk_test_key", srv.URL, "test")
	res := NewSuppressionResource().(*SuppressionResource)
	configureResource(t, ctx, res, cl)
	sc := resourceSchema(ctx, res)

	// Create
	plan := makePlan(t, ctx, sc, suppressionResourceModel{
		Email:  types.StringValue("Blocked@Example.com"),
		Reason: types.StringValue("manual"),
	})
	var cResp resource.CreateResponse
	cResp.State = tfsdk.State{Schema: sc}
	res.Create(ctx, resource.CreateRequest{Plan: plan}, &cResp)
	if cResp.Diagnostics.HasError() {
		t.Fatalf("Create failed: %v", cResp.Diagnostics)
	}

	// Read with gateway kind/ts across paginated response preserves reason="manual"
	var rResp resource.ReadResponse
	rResp.State = cResp.State
	res.Read(ctx, resource.ReadRequest{State: cResp.State}, &rResp)
	if rResp.Diagnostics.HasError() {
		t.Fatalf("Read failed: %v", rResp.Diagnostics)
	}
	var rm suppressionResourceModel
	rResp.State.Get(ctx, &rm)
	if rm.Email.ValueString() != "blocked@example.com" || rm.Reason.ValueString() != "manual" {
		t.Fatalf("unexpected Read state: %+v", rm)
	}

	// ImportState + Read populates reason from gateway kind so plan does not force replace
	var impResp resource.ImportStateResponse
	impResp.State = nullState(sc)
	res.ImportState(ctx, resource.ImportStateRequest{ID: "Blocked@Example.com"}, &impResp)
	if impResp.Diagnostics.HasError() {
		t.Fatalf("ImportState failed: %v", impResp.Diagnostics)
	}
	var impReadResp resource.ReadResponse
	impReadResp.State = impResp.State
	res.Read(ctx, resource.ReadRequest{State: impResp.State}, &impReadResp)
	if impReadResp.Diagnostics.HasError() {
		t.Fatalf("Read after ImportState failed: %v", impReadResp.Diagnostics)
	}
	var impModel suppressionResourceModel
	impReadResp.State.Get(ctx, &impModel)
	if impModel.Reason.ValueString() != "manual" {
		t.Fatalf("expected imported suppression reason=manual from kind, got %q", impModel.Reason.ValueString())
	}

	// Delete
	var dResp resource.DeleteResponse
	res.Delete(ctx, resource.DeleteRequest{State: rResp.State}, &dResp)
	if dResp.Diagnostics.HasError() || len(suppressed) != 0 {
		t.Fatalf("Delete failed: diag=%v remaining=%d", dResp.Diagnostics, len(suppressed))
	}
}

func TestWebhookTemplateAndTrackingSettingsLifecycle(t *testing.T) {
	ctx := context.Background()
	hookEvents := []string{"delivered", "bounced"}
	tplSubject := "Welcome"
	trackOpens := true
	trackClicks := false
	trackDomain := "track.acme.example"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/webhooks":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": 7, "url": "https://hooks.acme.example/v1", "events": []string{"bounced", "delivered"},
				"status": "active", "secret": "whs_once_123",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/webhooks/7":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": 7, "url": "https://hooks.acme.example/v1", "events": hookEvents, "status": "active",
			})
		case r.Method == http.MethodPatch && r.URL.Path == "/v1/webhooks/7":
			var body struct {
				URL    string   `json:"url"`
				Events []string `json:"events"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			hookEvents = body.Events
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id": 7, "url": body.URL, "events": hookEvents, "status": "active",
			})
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/webhooks/7":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 7, "deleted": true})

		case r.Method == http.MethodPost && r.URL.Path == "/v1/templates":
			var body client.Template
			_ = json.NewDecoder(r.Body).Decode(&body)
			tplSubject = body.Subject
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"slug": body.Slug, "name": body.Name, "subject": body.Subject,
				"html": body.HTML, "text": body.Text, "updated_at": "2026-12-10T00:00:00Z",
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/templates/welcome":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"slug": "welcome", "name": "Welcome", "subject": tplSubject,
				"html": "<p>Hi</p>", "text": "Hi", "updated_at": "2026-12-10T00:00:00Z",
			})
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/templates/welcome":
			_ = json.NewEncoder(w).Encode(map[string]any{"slug": "welcome", "deleted": true})

		case r.Method == http.MethodGet && r.URL.Path == "/v1/settings/tracking":
			var domPtr *string
			if trackDomain != "" {
				d := trackDomain
				domPtr = &d
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"track_opens": trackOpens, "track_clicks": trackClicks, "tracking_domain": domPtr,
				"custom_tracking_allowed": true, "cname_target": "trk.edge.example",
				"hostname_status": "active", "ssl_status": "active",
			})
		case r.Method == http.MethodPut && r.URL.Path == "/v1/settings/tracking":
			var body struct {
				TrackOpens     bool   `json:"track_opens"`
				TrackClicks    bool   `json:"track_clicks"`
				TrackingDomain string `json:"tracking_domain"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			trackOpens = body.TrackOpens
			trackClicks = body.TrackClicks
			trackDomain = body.TrackingDomain
			var domPtr *string
			if trackDomain != "" {
				d := trackDomain
				domPtr = &d
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"track_opens": trackOpens, "track_clicks": trackClicks, "tracking_domain": domPtr,
				"custom_tracking_allowed": true, "cname_target": "trk.edge.example",
				"hostname_status": "active", "ssl_status": "active",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	cl, _ := client.New("imk_test_key", srv.URL, "test")

	// ── Webhook resource (with SetAttribute) ──
	wRes := NewWebhookResource().(*WebhookResource)
	configureResource(t, ctx, wRes, cl)
	wSc := resourceSchema(ctx, wRes)
	if _, ok := wSc.Attributes["events"].(rschema.SetAttribute); !ok {
		t.Fatalf("expected webhook events attribute to be SetAttribute, got %T", wSc.Attributes["events"])
	}
	evSet, _ := types.SetValueFrom(ctx, types.StringType, []string{"delivered", "bounced"})
	wPlan := makePlan(t, ctx, wSc, webhookResourceModel{
		URL:    types.StringValue("https://hooks.acme.example/v1"),
		Events: evSet,
	})
	var wcResp resource.CreateResponse
	wcResp.State = tfsdk.State{Schema: wSc}
	wRes.Create(ctx, resource.CreateRequest{Plan: wPlan}, &wcResp)
	if wcResp.Diagnostics.HasError() {
		t.Fatalf("Webhook Create failed: %v", wcResp.Diagnostics)
	}
	var wm webhookResourceModel
	wcResp.State.Get(ctx, &wm)
	if wm.ID.ValueString() != "7" || wm.SigningSecret.ValueString() != "whs_once_123" || !wm.Events.Equal(evSet) {
		t.Fatalf("Webhook Create state mismatch (set ordering should match): %+v", wm)
	}
	var wrResp resource.ReadResponse
	wrResp.State = wcResp.State
	wRes.Read(ctx, resource.ReadRequest{State: wcResp.State}, &wrResp)
	if wrResp.Diagnostics.HasError() {
		t.Fatalf("Webhook Read failed: %v", wrResp.Diagnostics)
	}
	evUpdSet, _ := types.SetValueFrom(ctx, types.StringType, []string{"complained"})
	wUpdPlan := makePlan(t, ctx, wSc, webhookResourceModel{
		ID:            types.StringValue("7"),
		URL:           types.StringValue("https://hooks.acme.example/v2"),
		Events:        evUpdSet,
		SigningSecret: types.StringValue("whs_once_123"),
	})
	var wuResp resource.UpdateResponse
	wuResp.State = tfsdk.State{Schema: wSc}
	wRes.Update(ctx, resource.UpdateRequest{State: wrResp.State, Plan: wUpdPlan}, &wuResp)
	if wuResp.Diagnostics.HasError() {
		t.Fatalf("Webhook Update failed: %v", wuResp.Diagnostics)
	}
	var wdResp resource.DeleteResponse
	wRes.Delete(ctx, resource.DeleteRequest{State: wuResp.State}, &wdResp)
	if wdResp.Diagnostics.HasError() {
		t.Fatalf("Webhook Delete failed: %v", wdResp.Diagnostics)
	}

	// ── Template resource ──
	tRes := NewTemplateResource().(*TemplateResource)
	configureResource(t, ctx, tRes, cl)
	tSc := resourceSchema(ctx, tRes)
	tPlan := makePlan(t, ctx, tSc, templateResourceModel{
		Slug:    types.StringValue("welcome"),
		Name:    types.StringValue("Welcome"),
		Subject: types.StringValue("Hello"),
		HTML:    types.StringValue("<p>Hi</p>"),
		Text:    types.StringValue("Hi"),
	})
	var tcResp resource.CreateResponse
	tcResp.State = tfsdk.State{Schema: tSc}
	tRes.Create(ctx, resource.CreateRequest{Plan: tPlan}, &tcResp)
	if tcResp.Diagnostics.HasError() {
		t.Fatalf("Template Create failed: %v", tcResp.Diagnostics)
	}
	var trResp resource.ReadResponse
	trResp.State = tcResp.State
	tRes.Read(ctx, resource.ReadRequest{State: tcResp.State}, &trResp)
	if trResp.Diagnostics.HasError() {
		t.Fatalf("Template Read failed: %v", trResp.Diagnostics)
	}
	tUpdPlan := makePlan(t, ctx, tSc, templateResourceModel{
		ID:      types.StringValue("welcome"),
		Slug:    types.StringValue("welcome"),
		Name:    types.StringValue("Welcome"),
		Subject: types.StringValue("Hello v2"),
		HTML:    types.StringValue("<p>Hi</p>"),
		Text:    types.StringValue("Hi"),
	})
	var tuResp resource.UpdateResponse
	tuResp.State = tfsdk.State{Schema: tSc}
	tRes.Update(ctx, resource.UpdateRequest{State: trResp.State, Plan: tUpdPlan}, &tuResp)
	if tuResp.Diagnostics.HasError() || tplSubject != "Hello v2" {
		t.Fatalf("Template Update failed: diag=%v subject=%q", tuResp.Diagnostics, tplSubject)
	}
	var tdResp resource.DeleteResponse
	tRes.Delete(ctx, resource.DeleteRequest{State: tuResp.State}, &tdResp)
	if tdResp.Diagnostics.HasError() {
		t.Fatalf("Template Delete failed: %v", tdResp.Diagnostics)
	}

	// ── Tracking Settings resource ──
	tsRes := NewTrackingSettingsResource().(*TrackingSettingsResource)
	configureResource(t, ctx, tsRes, cl)
	tsSc := resourceSchema(ctx, tsRes)
	tsPlan := makePlan(t, ctx, tsSc, trackingSettingsResourceModel{
		TrackOpens:     types.BoolValue(true),
		TrackClicks:    types.BoolValue(false),
		TrackingDomain: types.StringValue("track.acme.example"),
	})
	var tscResp resource.CreateResponse
	tscResp.State = tfsdk.State{Schema: tsSc}
	tsRes.Create(ctx, resource.CreateRequest{Plan: tsPlan}, &tscResp)
	if tscResp.Diagnostics.HasError() {
		t.Fatalf("TrackingSettings Create failed: %v", tscResp.Diagnostics)
	}
	var tsm trackingSettingsResourceModel
	tscResp.State.Get(ctx, &tsm)
	if tsm.ID.ValueString() != "tracking" || !tsm.TrackOpens.ValueBool() || tsm.CNAMETarget.ValueString() != "trk.edge.example" {
		t.Fatalf("TrackingSettings Create state mismatch: %+v", tsm)
	}
	var tsrResp resource.ReadResponse
	tsrResp.State = tscResp.State
	tsRes.Read(ctx, resource.ReadRequest{State: tscResp.State}, &tsrResp)
	if tsrResp.Diagnostics.HasError() {
		t.Fatalf("TrackingSettings Read failed: %v", tsrResp.Diagnostics)
	}
	tsUpdPlan := makePlan(t, ctx, tsSc, trackingSettingsResourceModel{
		ID:             types.StringValue("tracking"),
		TrackOpens:     types.BoolValue(true),
		TrackClicks:    types.BoolValue(true),
		TrackingDomain: types.StringValue(""),
	})
	var tsuResp resource.UpdateResponse
	tsuResp.State = tfsdk.State{Schema: tsSc}
	tsRes.Update(ctx, resource.UpdateRequest{State: tsrResp.State, Plan: tsUpdPlan}, &tsuResp)
	if tsuResp.Diagnostics.HasError() || !trackClicks || trackDomain != "" {
		t.Fatalf("TrackingSettings Update failed: diag=%v clicks=%v dom=%q", tsuResp.Diagnostics, trackClicks, trackDomain)
	}
	var tsdResp resource.DeleteResponse
	tsRes.Delete(ctx, resource.DeleteRequest{State: tsuResp.State}, &tsdResp)
	if tsdResp.Diagnostics.HasError() || trackOpens || trackClicks || trackDomain != "" {
		t.Fatalf("TrackingSettings Delete reset failed: diag=%v opens=%v clicks=%v dom=%q", tsdResp.Diagnostics, trackOpens, trackClicks, trackDomain)
	}
}
