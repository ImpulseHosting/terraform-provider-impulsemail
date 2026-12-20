package provider

import (
	"context"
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
	_ resource.Resource                = &TrackingSettingsResource{}
	_ resource.ResourceWithImportState = &TrackingSettingsResource{}
)

type TrackingSettingsResource struct {
	client *client.Client
}

type trackingSettingsResourceModel struct {
	ID                    types.String `tfsdk:"id"`
	TrackOpens            types.Bool   `tfsdk:"track_opens"`
	TrackClicks           types.Bool   `tfsdk:"track_clicks"`
	TrackingDomain        types.String `tfsdk:"tracking_domain"`
	CustomTrackingAllowed types.Bool   `tfsdk:"custom_tracking_allowed"`
	CNAMETarget           types.String `tfsdk:"cname_target"`
	HostnameStatus        types.String `tfsdk:"hostname_status"`
	SSLStatus             types.String `tfsdk:"ssl_status"`
}

func NewTrackingSettingsResource() resource.Resource {
	return &TrackingSettingsResource{}
}

func (r *TrackingSettingsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_tracking_settings"
}

func (r *TrackingSettingsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages workspace-level open tracking, click tracking, and custom CNAME tracking domain settings (GET/PUT /v1/settings/tracking).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Singleton workspace identifier (tracking).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"track_opens": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "Enable default open-tracking pixel injection across outbound HTML emails.",
			},
			"track_clicks": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "Enable default click-tracking link rewriting across outbound HTML emails.",
			},
			"tracking_domain": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Description: "Optional custom CNAME tracking hostname belonging to a verified sending domain (e.g. track.yourdomain.com). Set to empty string to use the default tracking domain.",
			},
			"custom_tracking_allowed": schema.BoolAttribute{
				Computed:    true,
				Description: "Whether the current plan permits a custom tracking domain.",
			},
			"cname_target": schema.StringAttribute{
				Computed:    true,
				Description: "Target hostname to point your custom tracking domain CNAME record to.",
			},
			"hostname_status": schema.StringAttribute{
				Computed:    true,
				Description: "Live custom hostname verification status.",
			},
			"ssl_status": schema.StringAttribute{
				Computed:    true,
				Description: "Live TLS certificate provisioning status for the custom tracking domain.",
			},
		},
	}
}

func (r *TrackingSettingsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func applyTrackingSettingsToState(ts *client.TrackingSettings, state *trackingSettingsResourceModel) {
	state.ID = types.StringValue("tracking")
	state.TrackOpens = types.BoolValue(ts.TrackOpens)
	state.TrackClicks = types.BoolValue(ts.TrackClicks)
	if ts.TrackingDomain != nil {
		state.TrackingDomain = types.StringValue(strings.ToLower(strings.TrimSuffix(strings.TrimSpace(*ts.TrackingDomain), ".")))
	} else {
		state.TrackingDomain = types.StringValue("")
	}
	state.CustomTrackingAllowed = types.BoolValue(ts.CustomTrackingAllowed)
	if ts.CNAMETarget != nil && strings.TrimSpace(*ts.CNAMETarget) != "" {
		state.CNAMETarget = types.StringValue(*ts.CNAMETarget)
	} else {
		state.CNAMETarget = types.StringNull()
	}
	if ts.HostnameStatus != nil && strings.TrimSpace(*ts.HostnameStatus) != "" {
		state.HostnameStatus = types.StringValue(*ts.HostnameStatus)
	} else {
		state.HostnameStatus = types.StringNull()
	}
	if ts.SSLStatus != nil && strings.TrimSpace(*ts.SSLStatus) != "" {
		state.SSLStatus = types.StringValue(*ts.SSLStatus)
	} else {
		state.SSLStatus = types.StringNull()
	}
}

func (r *TrackingSettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan trackingSettingsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	updated, err := r.client.UpdateTrackingSettings(
		ctx,
		plan.TrackOpens.ValueBool(),
		plan.TrackClicks.ValueBool(),
		plan.TrackingDomain.ValueString(),
	)
	if err != nil {
		resp.Diagnostics.AddError("Failed to configure tracking settings", err.Error())
		return
	}
	applyTrackingSettingsToState(updated, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *TrackingSettingsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state trackingSettingsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	current, err := r.client.GetTrackingSettings(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read tracking settings", err.Error())
		return
	}
	applyTrackingSettingsToState(current, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *TrackingSettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan trackingSettingsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	updated, err := r.client.UpdateTrackingSettings(
		ctx,
		plan.TrackOpens.ValueBool(),
		plan.TrackClicks.ValueBool(),
		plan.TrackingDomain.ValueString(),
	)
	if err != nil {
		resp.Diagnostics.AddError("Failed to update tracking settings", err.Error())
		return
	}
	applyTrackingSettingsToState(updated, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *TrackingSettingsResource) Delete(ctx context.Context, _ resource.DeleteRequest, resp *resource.DeleteResponse) {
	// Reset singleton tracking settings back to disabled defaults on destroy.
	if _, err := r.client.UpdateTrackingSettings(ctx, false, false, ""); err != nil {
		resp.Diagnostics.AddError("Failed to reset tracking settings", err.Error())
	}
}

func (r *TrackingSettingsResource) ImportState(ctx context.Context, _ resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), "tracking")...)
}
