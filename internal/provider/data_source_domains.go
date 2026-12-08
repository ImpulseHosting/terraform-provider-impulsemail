package provider

import (
	"context"
	"fmt"

	"github.com/ImpulseHosting/terraform-provider-impulsemail/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &DomainsDataSource{}

type DomainsDataSource struct {
	client *client.Client
}

type domainItemModel struct {
	Domain        types.String `tfsdk:"domain"`
	DomainUID     types.String `tfsdk:"domain_uid"`
	Status        types.String `tfsdk:"status"`
	Verified      types.Bool   `tfsdk:"verified"`
	ListUnsubMode types.String `tfsdk:"list_unsub_mode"`
}

type domainsDataSourceModel struct {
	ID      types.String      `tfsdk:"id"`
	Domains []domainItemModel `tfsdk:"domains"`
}

func NewDomainsDataSource() datasource.DataSource {
	return &DomainsDataSource{}
}

func (d *DomainsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domains"
}

func (d *DomainsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists all sending domains configured in the ImpulseMail workspace.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
			},
			"domains": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"domain":          schema.StringAttribute{Computed: true},
						"domain_uid":      schema.StringAttribute{Computed: true},
						"status":          schema.StringAttribute{Computed: true},
						"verified":        schema.BoolAttribute{Computed: true},
						"list_unsub_mode": schema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *DomainsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *DomainsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	list, err := d.client.ListDomains(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Failed to list domains", err.Error())
		return
	}
	state := domainsDataSourceModel{
		ID:      types.StringValue("domains"),
		Domains: make([]domainItemModel, 0, len(list)),
	}
	for _, dom := range list {
		state.Domains = append(state.Domains, domainItemModel{
			Domain:        types.StringValue(dom.Domain),
			DomainUID:     types.StringValue(dom.DomainUID),
			Status:        types.StringValue(dom.Status),
			Verified:      types.BoolValue(dom.Verified),
			ListUnsubMode: types.StringValue(dom.ListUnsubMode),
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
