package provider

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/ImpulseHosting/terraform-provider-impulsemail/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &InboundRouteResource{}
	_ resource.ResourceWithImportState = &InboundRouteResource{}
)

type InboundRouteResource struct {
	client *client.Client
}

type inboundRouteModel struct {
	ID                 types.String `tfsdk:"id"`
	Domain             types.String `tfsdk:"domain"`
	Pattern            types.String `tfsdk:"pattern"`
	WebhookURL         types.String `tfsdk:"webhook_url"`
	IncludeAttachments types.Bool   `tfsdk:"include_attachments"`
	StripQuotes        types.Bool   `tfsdk:"strip_quotes"`
	SigningSecret      types.String `tfsdk:"signing_secret"`
}

func NewInboundRouteResource() resource.Resource { return &InboundRouteResource{} }

func (r *InboundRouteResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_inbound_route"
}

func (r *InboundRouteResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an ImpulseMail Inbound Email Parsing route (MX -> HMAC-signed JSON webhook).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"domain": schema.StringAttribute{
				Required:      true,
				Description:   "Inbound subdomain (e.g. inbound.yourdomain.com).",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"pattern": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Default:       stringdefault.StaticString("*"),
				Description:   "Recipient local-part match pattern (default *).",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"webhook_url": schema.StringAttribute{
				Required:      true,
				Description:   "Public HTTPS endpoint receiving parsed inbound JSON payloads.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"include_attachments": schema.BoolAttribute{
				Optional:      true,
				Computed:      true,
				Default:       booldefault.StaticBool(true),
				Description:   "Include base64-encoded attachments in webhook payload.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
			},
			"strip_quotes": schema.BoolAttribute{
				Optional:      true,
				Computed:      true,
				Default:       booldefault.StaticBool(true),
				Description:   "Strip quoted reply history from parsed text.",
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
			},
			"signing_secret": schema.StringAttribute{
				Computed:      true,
				Sensitive:     true,
				Description:   "HMAC-SHA256 signing secret for inbound webhook deliveries.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *InboundRouteResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *InboundRouteResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan inboundRouteModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	created, err := r.client.CreateInboundRoute(
		ctx,
		plan.Domain.ValueString(),
		plan.Pattern.ValueString(),
		plan.WebhookURL.ValueString(),
		plan.IncludeAttachments.ValueBool(),
		plan.StripQuotes.ValueBool(),
	)
	if err != nil {
		resp.Diagnostics.AddError("Failed to create inbound route", err.Error())
		return
	}
	plan.ID = types.StringValue(strconv.FormatInt(created.ID, 10))
	if created.SigningSecret != "" {
		plan.SigningSecret = types.StringValue(created.SigningSecret)
	} else {
		plan.SigningSecret = types.StringNull()
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *InboundRouteResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state inboundRouteModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, err := strconv.ParseInt(state.ID.ValueString(), 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid inbound route ID", err.Error())
		return
	}
	rt, err := r.client.GetInboundRoute(ctx, id)
	if errors.Is(err, client.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Failed to read inbound route", err.Error())
		return
	}
	state.Domain = types.StringValue(rt.Domain)
	state.Pattern = types.StringValue(rt.Pattern)
	state.WebhookURL = types.StringValue(rt.WebhookURL)
	state.IncludeAttachments = types.BoolValue(rt.IncludeAttachments)
	state.StripQuotes = types.BoolValue(rt.StripQuotes)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *InboundRouteResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError("Immutable resource", "Inbound routes require replacement when modified.")
}

func (r *InboundRouteResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state inboundRouteModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, err := strconv.ParseInt(state.ID.ValueString(), 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid inbound route ID", err.Error())
		return
	}
	if err := r.client.DeleteInboundRoute(ctx, id); err != nil && !errors.Is(err, client.ErrNotFound) {
		resp.Diagnostics.AddError("Failed to delete inbound route", err.Error())
	}
}

func (r *InboundRouteResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
