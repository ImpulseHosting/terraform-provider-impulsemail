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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &WebhookResource{}
	_ resource.ResourceWithImportState = &WebhookResource{}
)

type WebhookResource struct {
	client *client.Client
}

type webhookResourceModel struct {
	ID            types.String `tfsdk:"id"`
	URL           types.String `tfsdk:"url"`
	Events        types.List   `tfsdk:"events"`
	Status        types.String `tfsdk:"status"`
	SigningSecret types.String `tfsdk:"signing_secret"`
}

func NewWebhookResource() resource.Resource {
	return &WebhookResource{}
}

func (r *WebhookResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_webhook"
}

func (r *WebhookResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an HMAC-SHA256 signed ImpulseMail HTTPS webhook endpoint.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"url": schema.StringAttribute{
				Required:    true,
				Description: "Public HTTPS endpoint URL receiving signed webhook events.",
			},
			"events": schema.ListAttribute{
				Required:    true,
				ElementType: types.StringType,
				Description: "Subscribed event types (e.g. delivered, bounced, complained, deferred, opened, clicked, suppressed).",
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "Webhook endpoint status (active or disabled).",
			},
			"signing_secret": schema.StringAttribute{
				Computed:    true,
				Sensitive:   true,
				Description: "HMAC-SHA256 signing secret returned once on creation (verify X-Impulse-Signature header).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *WebhookResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *WebhookResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan webhookResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var events []string
	resp.Diagnostics.Append(plan.Events.ElementsAs(ctx, &events, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := r.client.CreateWebhook(ctx, plan.URL.ValueString(), events)
	if err != nil {
		resp.Diagnostics.AddError("Failed to create webhook", err.Error())
		return
	}
	plan.ID = types.StringValue(strconv.FormatInt(created.ID, 10))
	plan.URL = types.StringValue(created.URL)
	plan.Status = types.StringValue(created.Status)
	if created.Secret != "" {
		plan.SigningSecret = types.StringValue(created.Secret)
	} else {
		plan.SigningSecret = types.StringNull()
	}
	evList, diags := types.ListValueFrom(ctx, types.StringType, created.Events)
	resp.Diagnostics.Append(diags...)
	plan.Events = evList
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *WebhookResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state webhookResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, err := strconv.ParseInt(state.ID.ValueString(), 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid webhook ID in state", err.Error())
		return
	}
	hook, err := r.client.GetWebhook(ctx, id)
	if errors.Is(err, client.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Failed to read webhook", err.Error())
		return
	}
	state.URL = types.StringValue(hook.URL)
	state.Status = types.StringValue(hook.Status)
	evList, diags := types.ListValueFrom(ctx, types.StringType, hook.Events)
	resp.Diagnostics.Append(diags...)
	state.Events = evList
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *WebhookResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan webhookResourceModel
	var state webhookResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, err := strconv.ParseInt(state.ID.ValueString(), 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid webhook ID in state", err.Error())
		return
	}
	var events []string
	resp.Diagnostics.Append(plan.Events.ElementsAs(ctx, &events, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	updated, err := r.client.UpdateWebhook(ctx, id, plan.URL.ValueString(), events)
	if err != nil {
		resp.Diagnostics.AddError("Failed to update webhook", err.Error())
		return
	}
	plan.ID = state.ID
	plan.URL = types.StringValue(updated.URL)
	plan.Status = types.StringValue(updated.Status)
	plan.SigningSecret = state.SigningSecret
	evList, diags := types.ListValueFrom(ctx, types.StringType, updated.Events)
	resp.Diagnostics.Append(diags...)
	plan.Events = evList
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *WebhookResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state webhookResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, err := strconv.ParseInt(state.ID.ValueString(), 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid webhook ID in state", err.Error())
		return
	}
	if err := r.client.DeleteWebhook(ctx, id); err != nil && !errors.Is(err, client.ErrNotFound) {
		resp.Diagnostics.AddError("Failed to delete webhook", err.Error())
	}
}

func (r *WebhookResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
