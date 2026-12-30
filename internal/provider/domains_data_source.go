package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/tuzzmaniandevil/porkbun-go"
)

var _ datasource.DataSource = &DomainsDataSource{}

// domainObjectAttrs defines the attributes for the domain object.
var domainObjectAttrs = map[string]attr.Type{
	"domain":        types.StringType,
	"status":        types.StringType,
	"tld":           types.StringType,
	"security_lock": types.BoolType,
	"whois_privacy": types.BoolType,
	"auto_renew":    types.BoolType,
	"not_local":     types.BoolType,
	"labels": types.ListType{
		ElemType: types.ObjectType{AttrTypes: domainLabelObjectAttrs},
	},
}

func NewDomainsDataSource() datasource.DataSource {
	return &DomainsDataSource{}
}

// DomainsDataSource defines the data source implementation.
type DomainsDataSource struct {
	client *porkbun.Client
}

// DomainsDataSourceModel describes the data source data model.
type DomainsDataSourceModel struct {
	Domains       []DomainDataSourceModel `tfsdk:"domains"`
	IncludeLabels types.Bool              `tfsdk:"include_labels"`
}

func (d *DomainsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domains"
}

func (d *DomainsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Retrieves information about all domains registered with Porkbun.",
		Attributes: map[string]schema.Attribute{
			"domains": schema.ListAttribute{
				MarkdownDescription: "A list of domains registered with Porkbun.",
				Computed:            true,
				ElementType: types.ObjectType{
					AttrTypes: domainObjectAttrs,
				},
			},
			"include_labels": schema.BoolAttribute{
				MarkdownDescription: "Whether to include labels in the response. Defaults to true. Set to false to leave `labels` empty.",
				Optional:            true,
			},
		},
	}
}

func (d *DomainsDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = getPorkbunClient(req.ProviderData, &resp.Diagnostics)
}

func (d *DomainsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data DomainsDataSourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	domains, err := listDomains(ctx, d.client, data.IncludeLabels)
	if err != nil {
		addAPIDiagnostics(&resp.Diagnostics, "Error Listing Domains", err)
		return
	}

	data.Domains = make([]DomainDataSourceModel, len(domains))
	for i, domain := range domains {
		data.Domains[i] = domainModelFromAPI(domain)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// listDomains requests labels by default to preserve existing output.
func listDomains(ctx context.Context, client *porkbun.Client, includeLabels types.Bool) ([]porkbun.Domain, error) {
	opts := porkbun.DomainListOptions{IncludeLabels: porkbun.Yes}
	if !includeLabels.IsNull() && !includeLabels.ValueBool() {
		opts.IncludeLabels = porkbun.No
	}

	var start int64

	var result []porkbun.Domain
	for {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("context error: %w", ctx.Err())
		}

		opts.Start = &start

		resp, err := client.Domains.ListDomains(ctx, &opts)
		if err != nil {
			return nil, fmt.Errorf("error listing domains at start=%d: %w", start, err)
		}

		if len(resp.Domains) == 0 {
			break
		}

		result = append(result, resp.Domains...)
		start += int64(len(resp.Domains))
	}

	return result, nil
}
