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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &CredentialResource{}
	_ resource.ResourceWithImportState = &CredentialResource{}
)

type CredentialResource struct {
	client *client.Client
}

type credentialModel struct {
	ID             types.String `tfsdk:"id"`
	Label          types.String `tfsdk:"label"`
	Kind           types.String `tfsdk:"kind"`
	Scope          types.String `tfsdk:"scope"`
	AllowedDomains types.Set    `tfsdk:"allowed_domains"`
	AllowedIPs     types.Set    `tfsdk:"allowed_ips"`
	Username       types.String `tfsdk:"username"`
	KeyPrefix      types.String `tfsdk:"key_prefix"`
	Secret         types.String `tfsdk:"secret"`
}

func NewCredentialResource() resource.Resource { return &CredentialResource{} }

func (r *CredentialResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_credential"
}

func (r *CredentialResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a domain- and IP/CIDR-scoped ImpulseMail API key or SMTP relay credential.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"label": schema.StringAttribute{
				Required:      true,
				Description:   "Human-readable label for the credential.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"kind": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Default:       stringdefault.StaticString("api"),
				Description:   "Credential type: api or smtp.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"scope": schema.StringAttribute{
				Optional:      true,
				Computed:      true,
				Default:       stringdefault.StaticString("send"),
				Description:   "Permission scope: send or full.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"allowed_domains": schema.SetAttribute{
				Optional:      true,
				ElementType:   types.StringType,
				Description:   "Optional list of sending domains this credential is restricted to.",
				PlanModifiers: []planmodifier.Set{setplanmodifier.RequiresReplace()},
			},
			"allowed_ips": schema.SetAttribute{
				Optional:      true,
				ElementType:   types.StringType,
				Description:   "Optional list of up to 25 IPv4/IPv6 addresses or CIDR blocks allowed to authenticate.",
				PlanModifiers: []planmodifier.Set{setplanmodifier.RequiresReplace()},
			},
			"username": schema.StringAttribute{
				Computed:      true,
				Description:   "SMTP username (for kind = smtp).",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"key_prefix": schema.StringAttribute{
				Computed:      true,
				Description:   "Non-sensitive API key prefix (e.g. imk_...).",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"secret": schema.StringAttribute{
				Computed:      true,
				Sensitive:     true,
				Description:   "Generated API key or SMTP password returned once at creation.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *CredentialResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *CredentialResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan credentialModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	var allowedDomains, allowedIPs []string
	if !plan.AllowedDomains.IsNull() && !plan.AllowedDomains.IsUnknown() {
		resp.Diagnostics.Append(plan.AllowedDomains.ElementsAs(ctx, &allowedDomains, false)...)
	}
	if !plan.AllowedIPs.IsNull() && !plan.AllowedIPs.IsUnknown() {
		resp.Diagnostics.Append(plan.AllowedIPs.ElementsAs(ctx, &allowedIPs, false)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}
	created, err := r.client.CreateCredential(ctx, plan.Label.ValueString(), plan.Kind.ValueString(), plan.Scope.ValueString(), allowedDomains, allowedIPs)
	if err != nil {
		resp.Diagnostics.AddError("Failed to create credential", err.Error())
		return
	}
	plan.ID = types.StringValue(strconv.FormatInt(created.ID, 10))
	plan.Username = types.StringValue(created.Username)
	plan.KeyPrefix = types.StringValue(created.KeyPrefix)
	if created.Secret != "" {
		plan.Secret = types.StringValue(created.Secret)
	} else {
		plan.Secret = types.StringNull()
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *CredentialResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state credentialModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, err := strconv.ParseInt(state.ID.ValueString(), 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid credential ID", err.Error())
		return
	}
	cred, err := r.client.GetCredential(ctx, id)
	if errors.Is(err, client.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Failed to read credential", err.Error())
		return
	}
	state.Label = types.StringValue(cred.Label)
	state.Kind = types.StringValue(cred.Kind)
	state.Scope = types.StringValue(cred.Scope)
	state.Username = types.StringValue(cred.Username)
	state.KeyPrefix = types.StringValue(cred.KeyPrefix)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *CredentialResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError("Immutable resource", "Credentials require replacement when modified.")
}

func (r *CredentialResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state credentialModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, err := strconv.ParseInt(state.ID.ValueString(), 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid credential ID", err.Error())
		return
	}
	if err := r.client.DeleteCredential(ctx, id); err != nil && !errors.Is(err, client.ErrNotFound) {
		resp.Diagnostics.AddError("Failed to revoke credential", err.Error())
	}
}

func (r *CredentialResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
