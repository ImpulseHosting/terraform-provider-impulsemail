package provider

import (
	"context"
	"fmt"

	"github.com/ImpulseHosting/terraform-provider-impulsemail/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &DMARCReportsDataSource{}

type DMARCReportsDataSource struct {
	client *client.Client
}

type dmarcReportsDataSourceModel struct {
	ID            types.String  `tfsdk:"id"`
	Domain        types.String  `tfsdk:"domain"`
	Limit         types.Int64   `tfsdk:"limit"`
	TotalReports  types.Int64   `tfsdk:"total_reports"`
	TotalMessages types.Int64   `tfsdk:"total_messages"`
	PassRate      types.Float64 `tfsdk:"pass_rate"`
	DKIMPassRate  types.Float64 `tfsdk:"dkim_pass_rate"`
	SPFPassRate   types.Float64 `tfsdk:"spf_pass_rate"`
}

func NewDMARCReportsDataSource() datasource.DataSource {
	return &DMARCReportsDataSource{}
}

func (d *DMARCReportsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_dmarc_reports"
}

func (d *DMARCReportsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reads parsed DMARC aggregate alignment report statistics for the workspace or a specific sending domain.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{Computed: true},
			"domain": schema.StringAttribute{
				Optional:    true,
				Description: "Optional sending domain filter (e.g. yourdomain.com).",
			},
			"limit": schema.Int64Attribute{
				Optional:    true,
				Description: "Maximum number of aggregate reports to include (default: 30).",
			},
			"total_reports":  schema.Int64Attribute{Computed: true},
			"total_messages": schema.Int64Attribute{Computed: true},
			"pass_rate":      schema.Float64Attribute{Computed: true},
			"dkim_pass_rate": schema.Float64Attribute{Computed: true},
			"spf_pass_rate":  schema.Float64Attribute{Computed: true},
		},
	}
}

func (d *DMARCReportsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	cl, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("Expected *client.Client, got %T", req.ProviderData))
		return
	}
	d.client = cl
}

func (d *DMARCReportsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg dmarcReportsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}
	domain := ""
	if !cfg.Domain.IsNull() && !cfg.Domain.IsUnknown() {
		domain = cfg.Domain.ValueString()
	}
	limit := int64(30)
	if !cfg.Limit.IsNull() && !cfg.Limit.IsUnknown() && cfg.Limit.ValueInt64() > 0 {
		limit = cfg.Limit.ValueInt64()
	}
	res, err := d.client.GetDMARCReports(ctx, domain, limit)
	if err != nil {
		resp.Diagnostics.AddError("Failed to query DMARC reports", err.Error())
		return
	}
	id := "dmarc_reports"
	if domain != "" {
		id = "dmarc_reports:" + domain
	}
	cfg.ID = types.StringValue(id)
	cfg.TotalReports = types.Int64Value(res.TotalReports)
	cfg.TotalMessages = types.Int64Value(res.Summary.TotalMessages)
	if res.Summary.PassRate != nil {
		cfg.PassRate = types.Float64Value(*res.Summary.PassRate)
	} else {
		cfg.PassRate = types.Float64Null()
	}
	if res.Summary.DKIMPassRate != nil {
		cfg.DKIMPassRate = types.Float64Value(*res.Summary.DKIMPassRate)
	} else {
		cfg.DKIMPassRate = types.Float64Null()
	}
	if res.Summary.SPFPassRate != nil {
		cfg.SPFPassRate = types.Float64Value(*res.Summary.SPFPassRate)
	} else {
		cfg.SPFPassRate = types.Float64Null()
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &cfg)...)
}
