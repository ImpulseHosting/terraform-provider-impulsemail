package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/ImpulseHosting/terraform-provider-impulsemail/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &MtaStsResource{}
	_ resource.ResourceWithImportState = &MtaStsResource{}
)

type MtaStsResource struct {
	client *client.Client
}

type mtaStsModel struct {
	ID             types.String `tfsdk:"id"`
	Domain         types.String `tfsdk:"domain"`
	Mode           types.String `tfsdk:"mode"`
	MXPatterns     types.List   `tfsdk:"mx_patterns"`
	MaxAge         types.Int64  `tfsdk:"max_age"`
	PolicyID       types.String `tfsdk:"policy_id"`
	HostnameStatus types.String `tfsdk:"hostname_status"`
	SSLStatus      types.String `tfsdk:"ssl_status"`
}

func NewMtaStsResource() resource.Resource { return &MtaStsResource{} }

func (r *MtaStsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mtasts"
}

func (r *MtaStsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an ImpulseMail Domain Shield Hosted MTA-STS (RFC 8461) policy with automatic Edge DV HTTPS.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"domain": schema.StringAttribute{
				Required:    true,
				Description: "Domain name for the Hosted MTA-STS policy.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"mode": schema.StringAttribute{
				Required:    true,
				Description: "MTA-STS enforcement mode: testing, enforce, or none.",
			},
			"mx_patterns": schema.ListAttribute{
				Required:    true,
				ElementType: types.StringType,
				Description: "Authorized MX hostname patterns (e.g. aspmx.l.google.com, *.aspmx.l.google.com).",
			},
			"max_age": schema.Int64Attribute{
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(604800),
				Description: "Policy cache max_age in seconds (default 604800 / 7 days).",
			},
			"policy_id": schema.StringAttribute{
				Computed:    true,
				Description: "Current RFC 8461 _mta-sts TXT policy id (auto-rotated on change).",
			},
			"hostname_status": schema.StringAttribute{
				Computed:    true,
				Description: "Cloudflare for SaaS custom-hostname status for mta-sts.<domain>.",
			},
			"ssl_status": schema.StringAttribute{
				Computed:    true,
				Description: "Automatic Edge DV HTTPS certificate status for mta-sts.<domain>.",
			},
		},
	}
}

func (r *MtaStsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *MtaStsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan mtaStsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var mxPatterns []string
	resp.Diagnostics.Append(plan.MXPatterns.ElementsAs(ctx, &mxPatterns, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	saved, err := r.client.SaveMtaSts(ctx, plan.Domain.ValueString(), plan.Mode.ValueString(), mxPatterns, plan.MaxAge.ValueInt64())
	if err != nil {
		resp.Diagnostics.AddError("Failed to save Hosted MTA-STS policy", err.Error())
		return
	}
	plan.ID = types.StringValue(saved.Domain)
	plan.PolicyID = types.StringValue(saved.PolicyID)
	plan.HostnameStatus = types.StringValue(saved.HostnameStatus)
	plan.SSLStatus = types.StringValue(saved.SSLStatus)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *MtaStsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan mtaStsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var mxPatterns []string
	resp.Diagnostics.Append(plan.MXPatterns.ElementsAs(ctx, &mxPatterns, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	saved, err := r.client.SaveMtaSts(ctx, plan.Domain.ValueString(), plan.Mode.ValueString(), mxPatterns, plan.MaxAge.ValueInt64())
	if err != nil {
		resp.Diagnostics.AddError("Failed to update Hosted MTA-STS policy", err.Error())
		return
	}
	plan.ID = types.StringValue(saved.Domain)
	plan.PolicyID = types.StringValue(saved.PolicyID)
	plan.HostnameStatus = types.StringValue(saved.HostnameStatus)
	plan.SSLStatus = types.StringValue(saved.SSLStatus)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *MtaStsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state mtaStsModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	pol, err := r.client.GetMtaSts(ctx, state.Domain.ValueString())
	if errors.Is(err, client.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Failed to read Hosted MTA-STS policy", err.Error())
		return
	}
	state.ID = types.StringValue(pol.Domain)
	state.Domain = types.StringValue(pol.Domain)
	state.Mode = types.StringValue(pol.Mode)
	state.MaxAge = types.Int64Value(pol.MaxAge)
	state.PolicyID = types.StringValue(pol.PolicyID)
	state.HostnameStatus = types.StringValue(pol.HostnameStatus)
	state.SSLStatus = types.StringValue(pol.SSLStatus)
	mxList, diags := types.ListValueFrom(ctx, types.StringType, pol.MXPatterns)
	resp.Diagnostics.Append(diags...)
	state.MXPatterns = mxList
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *MtaStsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state mtaStsModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteMtaSts(ctx, state.Domain.ValueString()); err != nil && !errors.Is(err, client.ErrNotFound) {
		resp.Diagnostics.AddError("Failed to delete Hosted MTA-STS policy", err.Error())
	}
}

func (r *MtaStsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("domain"), req, resp)
}
