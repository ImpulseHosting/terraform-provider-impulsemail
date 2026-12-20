package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ImpulseHosting/terraform-provider-impulsemail/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &DomainResource{}
	_ resource.ResourceWithImportState = &DomainResource{}
	_ resource.ResourceWithModifyPlan  = &DomainResource{}
)

type DomainResource struct {
	client *client.Client
}

type domainResourceModel struct {
	ID             types.String `tfsdk:"id"`
	Domain         types.String `tfsdk:"domain"`
	DomainUID      types.String `tfsdk:"domain_uid"`
	ListUnsubMode  types.String `tfsdk:"list_unsub_mode"`
	IsDefault      types.Bool   `tfsdk:"is_default"`
	Status         types.String `tfsdk:"status"`
	Verified       types.Bool   `tfsdk:"verified"`
	DKIMSelector   types.String `tfsdk:"dkim_selector"`
	DNSRecordsJSON types.String `tfsdk:"dns_records_json"`
}

func NewDomainResource() resource.Resource {
	return &DomainResource{}
}

func (r *DomainResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domain"
}

func (r *DomainResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an ImpulseMail sending domain and exposes its copy-ready DNS records (Verification TXT, DKIM CNAME, Return-Path CNAME, DMARC TXT).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"domain": schema.StringAttribute{
				Required:    true,
				Description: "Sending domain name (e.g. yourdomain.com). Changing this forces a new resource.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"list_unsub_mode": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("off"),
				Description: "RFC 8058 List-Unsubscribe header mode: off, mailto, or oneclick.",
			},
			"is_default": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "Whether this verified domain is the default sender for the workspace. A domain must pass DNS verification before setting is_default = true.",
			},
			"domain_uid": schema.StringAttribute{
				Computed:    true,
				Description: "Stable domain UID used in DKIM CNAME targets.",
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "Verification lifecycle status (pending_dns, verified, halted).",
			},
			"verified": schema.BoolAttribute{
				Computed:    true,
				Description: "True once Verification TXT, DKIM CNAME, and Return-Path CNAME have passed DNS checks.",
			},
			"dkim_selector": schema.StringAttribute{
				Computed:    true,
				Description: "Active DKIM selector for this domain (default: im).",
			},
			"dns_records_json": schema.StringAttribute{
				Computed:    true,
				Description: "JSON-encoded object map of required DNS records keyed by record purpose (dkim, return_path, dmarc, ownership) for automating DNS provisioning.",
			},
		},
	}
}

func (r *DomainResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	cl, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("Expected *client.Client, got %T", req.ProviderData))
		return
	}
	r.client = cl
}

func (r *DomainResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// Only guard Create plans (State is null, Plan is non-null).
	if !req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var plan domainResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !plan.IsDefault.IsNull() && !plan.IsDefault.IsUnknown() && plan.IsDefault.ValueBool() {
		resp.Diagnostics.AddAttributeError(
			path.Root("is_default"),
			"Cannot set is_default = true on a new sending domain",
			"Newly created sending domains start in pending_dns status and must pass DNS verification before they can be marked as the default sender. Create the domain with is_default = false, verify DNS records, and then set is_default = true in a subsequent apply.",
		)
	}
}

func applyDomainToState(d *client.Domain, state *domainResourceModel) {
	state.ID = types.StringValue(d.Domain)
	state.Domain = types.StringValue(d.Domain)
	state.DomainUID = types.StringValue(d.DomainUID)
	state.Status = types.StringValue(d.Status)
	state.Verified = types.BoolValue(d.Verified)
	state.IsDefault = types.BoolValue(d.IsDefault)
	state.DKIMSelector = types.StringValue(d.DKIMSelector)
	if d.ListUnsubMode != "" {
		state.ListUnsubMode = types.StringValue(d.ListUnsubMode)
	} else {
		state.ListUnsubMode = types.StringValue("off")
	}
	rawDNS := strings.TrimSpace(string(d.DNSRecords))
	if rawDNS != "" && rawDNS != "null" {
		state.DNSRecordsJSON = types.StringValue(rawDNS)
	} else {
		state.DNSRecordsJSON = types.StringValue("{}")
	}
}

func (r *DomainResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan domainResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !plan.IsDefault.IsNull() && !plan.IsDefault.IsUnknown() && plan.IsDefault.ValueBool() {
		resp.Diagnostics.AddAttributeError(
			path.Root("is_default"),
			"Cannot set is_default = true on a new sending domain",
			"Newly created sending domains start in pending_dns status and must pass DNS verification before they can be marked as the default sender. Create the domain with is_default = false, verify DNS records, and then set is_default = true in a subsequent apply.",
		)
		return
	}
	domName := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(plan.Domain.ValueString()), "."))
	created, err := r.client.CreateDomain(ctx, domName, plan.ListUnsubMode.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to create sending domain", err.Error())
		return
	}
	applyDomainToState(created, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *DomainResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state domainResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	dom, err := r.client.GetDomain(ctx, state.Domain.ValueString())
	if errors.Is(err, client.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Failed to read sending domain", err.Error())
		return
	}
	applyDomainToState(dom, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *DomainResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan domainResourceModel
	var state domainResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	mode := plan.ListUnsubMode.ValueString()
	var defPtr *bool
	if !plan.IsDefault.IsNull() && !plan.IsDefault.IsUnknown() && !plan.IsDefault.Equal(state.IsDefault) {
		v := plan.IsDefault.ValueBool()
		defPtr = &v
	}
	updated, err := r.client.UpdateDomain(ctx, plan.Domain.ValueString(), &mode, defPtr)
	if err != nil {
		resp.Diagnostics.AddError("Failed to update sending domain", err.Error())
		return
	}
	applyDomainToState(updated, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *DomainResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state domainResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteDomain(ctx, state.Domain.ValueString()); err != nil && !errors.Is(err, client.ErrNotFound) {
		resp.Diagnostics.AddError("Failed to delete sending domain", err.Error())
	}
}

func (r *DomainResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	clean := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(req.ID), "."))
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), clean)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("domain"), clean)...)
}
