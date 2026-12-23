package provider

import (
	"context"
	"os"
	"strings"

	"github.com/ImpulseHosting/terraform-provider-impulsemail/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ provider.Provider = &ImpulseMailProvider{}

type ImpulseMailProvider struct {
	version string
}

type impulseMailProviderModel struct {
	APIKey  types.String `tfsdk:"api_key"`
	BaseURL types.String `tfsdk:"base_url"`
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &ImpulseMailProvider{version: version}
	}
}

func (p *ImpulseMailProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "impulsemail"
	resp.Version = p.version
}

func (p *ImpulseMailProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manage ImpulseMail sending domains, signed HTTPS webhooks, email templates, suppressions, and DMARC alignment reports as code.",
		Attributes: map[string]schema.Attribute{
			"api_key": schema.StringAttribute{
				Description: "ImpulseMail Full-scope API key (imk_...). May also be set via IMPULSEMAIL_API_KEY.",
				Optional:    true,
				Sensitive:   true,
			},
			"base_url": schema.StringAttribute{
				Description: "Optional ImpulseMail API base URL (default: https://api.impulsemail.io). May also be set via IMPULSEMAIL_BASE_URL.",
				Optional:    true,
			},
		},
	}
}

func (p *ImpulseMailProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg impulseMailProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiKey := strings.TrimSpace(os.Getenv("IMPULSEMAIL_API_KEY"))
	if !cfg.APIKey.IsNull() && !cfg.APIKey.IsUnknown() {
		apiKey = strings.TrimSpace(cfg.APIKey.ValueString())
	}
	baseURL := strings.TrimSpace(os.Getenv("IMPULSEMAIL_BASE_URL"))
	if !cfg.BaseURL.IsNull() && !cfg.BaseURL.IsUnknown() {
		baseURL = strings.TrimSpace(cfg.BaseURL.ValueString())
	}

	cl, err := client.New(apiKey, baseURL, p.version)
	if err != nil {
		resp.Diagnostics.AddAttributeError(
			path.Root("base_url"),
			"Invalid ImpulseMail provider configuration",
			err.Error(),
		)
		return
	}
	resp.DataSourceData = cl
	resp.ResourceData = cl
}

func (p *ImpulseMailProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewDomainResource,
		NewWebhookResource,
		NewTemplateResource,
		NewSuppressionResource,
		NewTrackingSettingsResource,
		NewMtaStsResource,
		NewCredentialResource,
		NewLayoutResource,
		NewTopicResource,
		NewInboundRouteResource,
	}
}

func (p *ImpulseMailProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewDomainsDataSource,
		NewDMARCReportsDataSource,
	}
}
