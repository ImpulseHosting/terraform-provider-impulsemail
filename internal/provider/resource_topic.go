package provider

import (
	"context"
	"errors"
	"fmt"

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
	_ resource.Resource                = &TopicResource{}
	_ resource.ResourceWithImportState = &TopicResource{}
)

type TopicResource struct {
	client *client.Client
}

type topicModel struct {
	ID                types.String `tfsdk:"id"`
	Slug              types.String `tfsdk:"slug"`
	Name              types.String `tfsdk:"name"`
	Description       types.String `tfsdk:"description"`
	DefaultSubscribed types.Bool   `tfsdk:"default_subscribed"`
}

func NewTopicResource() resource.Resource { return &TopicResource{} }

func (r *TopicResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_topic"
}

func (r *TopicResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an ImpulseMail Preference Center subscription topic.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"slug": schema.StringAttribute{
				Required:      true,
				Description:   "Unique topic slug (e.g. product-updates).",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Display name shown to recipients in the Preference Center.",
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Description: "Description shown to recipients.",
			},
			"default_subscribed": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Whether new recipients start subscribed by default.",
			},
		},
	}
}

func (r *TopicResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *TopicResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan topicModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	saved, err := r.client.SaveTopic(ctx, plan.Slug.ValueString(), plan.Name.ValueString(), plan.Description.ValueString(), plan.DefaultSubscribed.ValueBool())
	if err != nil {
		resp.Diagnostics.AddError("Failed to create topic", err.Error())
		return
	}
	plan.ID = types.StringValue(saved.Slug)
	plan.Slug = types.StringValue(saved.Slug)
	plan.Name = types.StringValue(saved.Name)
	plan.Description = types.StringValue(saved.Description)
	plan.DefaultSubscribed = types.BoolValue(saved.DefaultSubscribed)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *TopicResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state topicModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	t, err := r.client.GetTopic(ctx, state.Slug.ValueString())
	if errors.Is(err, client.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Failed to read topic", err.Error())
		return
	}
	state.ID = types.StringValue(t.Slug)
	state.Name = types.StringValue(t.Name)
	state.Description = types.StringValue(t.Description)
	state.DefaultSubscribed = types.BoolValue(t.DefaultSubscribed)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *TopicResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan topicModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	saved, err := r.client.SaveTopic(ctx, plan.Slug.ValueString(), plan.Name.ValueString(), plan.Description.ValueString(), plan.DefaultSubscribed.ValueBool())
	if err != nil {
		resp.Diagnostics.AddError("Failed to update topic", err.Error())
		return
	}
	plan.ID = types.StringValue(saved.Slug)
	plan.Name = types.StringValue(saved.Name)
	plan.Description = types.StringValue(saved.Description)
	plan.DefaultSubscribed = types.BoolValue(saved.DefaultSubscribed)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *TopicResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state topicModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteTopic(ctx, state.Slug.ValueString()); err != nil && !errors.Is(err, client.ErrNotFound) {
		resp.Diagnostics.AddError("Failed to delete topic", err.Error())
	}
}

func (r *TopicResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("slug"), req, resp)
}
