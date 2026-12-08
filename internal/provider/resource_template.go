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
	_ resource.Resource                = &TemplateResource{}
	_ resource.ResourceWithImportState = &TemplateResource{}
)

type TemplateResource struct {
	client *client.Client
}

type templateResourceModel struct {
	ID        types.String `tfsdk:"id"`
	Slug      types.String `tfsdk:"slug"`
	Name      types.String `tfsdk:"name"`
	Subject   types.String `tfsdk:"subject"`
	HTML      types.String `tfsdk:"html"`
	Text      types.String `tfsdk:"text"`
	UpdatedAt types.String `tfsdk:"updated_at"`
}

func NewTemplateResource() resource.Resource {
	return &TemplateResource{}
}

func (r *TemplateResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_template"
}

func (r *TemplateResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a reusable ImpulseMail Template Studio email template with {{variable}} placeholders.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"slug": schema.StringAttribute{
				Required:    true,
				Description: "Lowercase template slug (1-64 characters: a-z, 0-9, -, _). Changing this forces a new resource.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Human-readable template display name (defaults to slug).",
			},
			"subject": schema.StringAttribute{
				Required:    true,
				Description: "Email subject line (supports {{variable}} interpolation).",
			},
			"html": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Description: "HTML email body (at least one of html or text is required).",
			},
			"text": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Description: "Plain-text email body (at least one of html or text is required).",
			},
			"updated_at": schema.StringAttribute{
				Computed:    true,
				Description: "ISO-8601 timestamp when the template was last updated.",
			},
		},
	}
}

func (r *TemplateResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *TemplateResource) save(ctx context.Context, plan *templateResourceModel) error {
	slug := strings.ToLower(strings.TrimSpace(plan.Slug.ValueString()))
	name := strings.TrimSpace(plan.Name.ValueString())
	if name == "" {
		name = slug
	}
	saved, err := r.client.SaveTemplate(ctx, client.Template{
		Slug:    slug,
		Name:    name,
		Subject: plan.Subject.ValueString(),
		HTML:    plan.HTML.ValueString(),
		Text:    plan.Text.ValueString(),
	})
	if err != nil {
		return err
	}
	plan.ID = types.StringValue(saved.Slug)
	plan.Slug = types.StringValue(saved.Slug)
	plan.Name = types.StringValue(saved.Name)
	plan.Subject = types.StringValue(saved.Subject)
	plan.HTML = types.StringValue(saved.HTML)
	plan.Text = types.StringValue(saved.Text)
	plan.UpdatedAt = types.StringValue(saved.UpdatedAt)
	return nil
}

func (r *TemplateResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan templateResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.save(ctx, &plan); err != nil {
		resp.Diagnostics.AddError("Failed to create template", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *TemplateResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state templateResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tpl, err := r.client.GetTemplate(ctx, state.Slug.ValueString())
	if errors.Is(err, client.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Failed to read template", err.Error())
		return
	}
	state.ID = types.StringValue(tpl.Slug)
	state.Slug = types.StringValue(tpl.Slug)
	state.Name = types.StringValue(tpl.Name)
	state.Subject = types.StringValue(tpl.Subject)
	state.HTML = types.StringValue(tpl.HTML)
	state.Text = types.StringValue(tpl.Text)
	state.UpdatedAt = types.StringValue(tpl.UpdatedAt)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *TemplateResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan templateResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.save(ctx, &plan); err != nil {
		resp.Diagnostics.AddError("Failed to update template", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *TemplateResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state templateResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteTemplate(ctx, state.Slug.ValueString()); err != nil && !errors.Is(err, client.ErrNotFound) {
		resp.Diagnostics.AddError("Failed to delete template", err.Error())
	}
}

func (r *TemplateResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	clean := strings.ToLower(strings.TrimSpace(req.ID))
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), clean)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("slug"), clean)...)
}
