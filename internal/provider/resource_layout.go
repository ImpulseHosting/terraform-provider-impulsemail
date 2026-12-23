package provider

import (
	"context"
	"errors"
	"fmt"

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
	_ resource.Resource                = &LayoutResource{}
	_ resource.ResourceWithImportState = &LayoutResource{}
)

type LayoutResource struct {
	client *client.Client
}

type layoutModel struct {
	ID   types.String `tfsdk:"id"`
	Slug types.String `tfsdk:"slug"`
	Name types.String `tfsdk:"name"`
	HTML types.String `tfsdk:"html"`
	Text types.String `tfsdk:"text"`
}

func NewLayoutResource() resource.Resource { return &LayoutResource{} }

func (r *LayoutResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_layout"
}

func (r *LayoutResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a reusable ImpulseMail Master Layout containing {{{@content}}}.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"slug": schema.StringAttribute{
				Required:      true,
				Description:   "Unique layout slug.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Display name for the Master Layout.",
			},
			"html": schema.StringAttribute{
				Required:    true,
				Description: "HTML shell containing the {{{@content}}} placeholder.",
			},
			"text": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Description: "Optional plain-text shell containing {{{@content}}}.",
			},
		},
	}
}

func (r *LayoutResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *LayoutResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan layoutModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	saved, err := r.client.SaveLayout(ctx, plan.Slug.ValueString(), plan.Name.ValueString(), plan.HTML.ValueString(), plan.Text.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to create layout", err.Error())
		return
	}
	plan.ID = types.StringValue(saved.Slug)
	plan.Slug = types.StringValue(saved.Slug)
	plan.Name = types.StringValue(saved.Name)
	plan.HTML = types.StringValue(saved.HTML)
	plan.Text = types.StringValue(saved.Text)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *LayoutResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state layoutModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ly, err := r.client.GetLayout(ctx, state.Slug.ValueString())
	if errors.Is(err, client.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Failed to read layout", err.Error())
		return
	}
	state.ID = types.StringValue(ly.Slug)
	state.Name = types.StringValue(ly.Name)
	state.HTML = types.StringValue(ly.HTML)
	state.Text = types.StringValue(ly.Text)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *LayoutResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan layoutModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	saved, err := r.client.SaveLayout(ctx, plan.Slug.ValueString(), plan.Name.ValueString(), plan.HTML.ValueString(), plan.Text.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to update layout", err.Error())
		return
	}
	plan.ID = types.StringValue(saved.Slug)
	plan.Name = types.StringValue(saved.Name)
	plan.HTML = types.StringValue(saved.HTML)
	plan.Text = types.StringValue(saved.Text)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *LayoutResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state layoutModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteLayout(ctx, state.Slug.ValueString()); err != nil && !errors.Is(err, client.ErrNotFound) {
		resp.Diagnostics.AddError("Failed to delete layout", err.Error())
	}
}

func (r *LayoutResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("slug"), req, resp)
}
