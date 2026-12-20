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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &SuppressionResource{}
	_ resource.ResourceWithImportState = &SuppressionResource{}
)

type SuppressionResource struct {
	client *client.Client
}

type suppressionResourceModel struct {
	ID     types.String `tfsdk:"id"`
	Email  types.String `tfsdk:"email"`
	Reason types.String `tfsdk:"reason"`
}

func NewSuppressionResource() resource.Resource {
	return &SuppressionResource{}
}

func (r *SuppressionResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_suppression"
}

func (r *SuppressionResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a suppressed recipient email address in your ImpulseMail workspace.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"email": schema.StringAttribute{
				Required:    true,
				Description: "Recipient email address to suppress. Changing this forces a new resource.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"reason": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("manual"),
				Description: "Suppression reason (default: manual).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

func (r *SuppressionResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *SuppressionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan suppressionResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	email := strings.ToLower(strings.TrimSpace(plan.Email.ValueString()))
	reason := strings.TrimSpace(plan.Reason.ValueString())
	if reason == "" {
		reason = "manual"
	}
	if err := r.client.AddSuppression(ctx, email, reason); err != nil {
		resp.Diagnostics.AddError("Failed to create suppression", err.Error())
		return
	}
	plan.ID = types.StringValue(email)
	plan.Email = types.StringValue(email)
	plan.Reason = types.StringValue(reason)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *SuppressionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state suppressionResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	sup, err := r.client.FindSuppression(ctx, state.Email.ValueString())
	if errors.Is(err, client.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Failed to read suppression", err.Error())
		return
	}
	state.ID = types.StringValue(strings.ToLower(strings.TrimSpace(sup.Email)))
	state.Email = types.StringValue(strings.ToLower(strings.TrimSpace(sup.Email)))
	resolvedReason := strings.TrimSpace(sup.Reason)
	if resolvedReason == "" {
		resolvedReason = strings.TrimSpace(sup.Kind)
	}
	if resolvedReason != "" {
		state.Reason = types.StringValue(resolvedReason)
	} else if state.Reason.IsNull() || state.Reason.IsUnknown() {
		state.Reason = types.StringValue("manual")
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *SuppressionResource) Update(_ context.Context, _ resource.UpdateRequest, _ *resource.UpdateResponse) {
	// All user-configurable attributes are ForceNew.
}

func (r *SuppressionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state suppressionResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.RemoveSuppression(ctx, state.Email.ValueString()); err != nil && !errors.Is(err, client.ErrNotFound) {
		resp.Diagnostics.AddError("Failed to delete suppression", err.Error())
	}
}

func (r *SuppressionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	clean := strings.ToLower(strings.TrimSpace(req.ID))
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), clean)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("email"), clean)...)
}
