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

// Ensure provider defined types fully satisfy framework interfaces.
var _ datasource.DataSource = &DomainDataSource{}

// domainLabelObjectAttrs defines the attributes for the domain label object.
var domainLabelObjectAttrs = map[string]attr.Type{
	"id":    types.StringType,
	"title": types.StringType,
	"color": types.StringType,
}

func NewDomainDataSource() datasource.DataSource {
	return &DomainDataSource{}
}

// DomainDataSource defines the data source implementation.
type DomainDataSource struct {
	client *porkbun.Client
}

// DomainDataSourceModel describes the data source data model.
type DomainDataSourceModel struct {
	Domain       types.String       `tfsdk:"domain"`
	Status       types.String       `tfsdk:"status"`
	TLD          types.String       `tfsdk:"tld"`
	SecurityLock types.Bool         `tfsdk:"security_lock"`
	WhoisPrivacy types.Bool         `tfsdk:"whois_privacy"`
	AutoRenew    types.Bool         `tfsdk:"auto_renew"`
	NotLocal     types.Bool         `tfsdk:"not_local"`
	Labels       []domainLabelModel `tfsdk:"labels"`
}

func (d *DomainDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domain"
}

func (d *DomainDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Retrieve information about a specific domain.",
		Attributes: map[string]schema.Attribute{
			"domain": schema.StringAttribute{
				MarkdownDescription: "The domain name to retrieve information for. Must be a domain registered with or managed through Porkbun.",
				Required:            true,
			},
			"status": schema.StringAttribute{
				MarkdownDescription: "The current status of the domain (e.g., 'ACTIVE', 'EXPIRED', etc.).",
				Computed:            true,
			},
			"tld": schema.StringAttribute{
				MarkdownDescription: "The top-level domain (TLD) of the domain (e.g., 'com', 'org', 'net').",
				Computed:            true,
			},
			"whois_privacy": schema.BoolAttribute{
				MarkdownDescription: "Indicates whether WHOIS privacy protection is enabled for the domain, which hides personal contact information in public WHOIS records.",
				Computed:            true,
			},
			"security_lock": schema.BoolAttribute{
				MarkdownDescription: "Indicates whether the domain transfer lock is enabled, which prevents unauthorized domain transfers to other registrars.",
				Computed:            true,
			},
			"auto_renew": schema.BoolAttribute{
				MarkdownDescription: "Indicates whether automatic renewal is enabled for the domain. When enabled, the domain will be automatically renewed before expiration.",
				Computed:            true,
			},
			"not_local": schema.BoolAttribute{
				MarkdownDescription: "Indicates if the domain is registered elsewhere but using Porkbun's DNS (true) or if it's registered with Porkbun (false).",
				Computed:            true,
			},
			"labels": schema.ListAttribute{
				MarkdownDescription: "A list of labels associated with the domain. Labels are used to categorize and organize domains within your Porkbun account.",
				Computed:            true,
				ElementType:         types.ObjectType{AttrTypes: domainLabelObjectAttrs},
			},
		},
	}
}

func (d *DomainDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = getPorkbunClient(req.ProviderData, &resp.Diagnostics)
}

func (d *DomainDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data DomainDataSourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiResp, err := d.client.Domains.GetDomain(ctx, data.Domain.ValueString(), &porkbun.GetDomainOptions{
		IncludeLabels: porkbun.Yes,
	})
	if err != nil {
		addAPIDiagnostics(&resp.Diagnostics, fmt.Sprintf("Unable to find domain %s", data.Domain.ValueString()), err)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, domainModelFromAPI(apiResp.Domain))...)
}

type domainLabelModel struct {
	ID    string `tfsdk:"id"`
	Title string `tfsdk:"title"`
	Color string `tfsdk:"color"`
}

func domainModelFromAPI(domain porkbun.Domain) DomainDataSourceModel {
	// Keep omitted labels as an empty list in Terraform state.
	labels := make([]domainLabelModel, len(domain.Labels))
	for i, label := range domain.Labels {
		labels[i] = domainLabelModel{ID: label.ID, Title: label.Title, Color: label.Color}
	}
	return DomainDataSourceModel{
		Domain:       types.StringValue(domain.Domain),
		Status:       types.StringValue(domain.Status),
		TLD:          types.StringValue(domain.TLD),
		SecurityLock: types.BoolValue(bool(domain.SecurityLock)),
		WhoisPrivacy: types.BoolValue(bool(domain.WhoisPrivacy)),
		AutoRenew:    types.BoolValue(bool(domain.AutoRenew)),
		NotLocal:     types.BoolValue(bool(domain.NotLocal)),
		Labels:       labels,
	}
}
