package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"

	"github.com/tuzzmaniandevil/porkbun-go"
)

// Ensure provider defined types fully satisfy framework interfaces.
var _ datasource.DataSource = &SSLDataSource{}

func NewSSLDataSource() datasource.DataSource {
	return &SSLDataSource{}
}

// SSLDataSource defines the data source implementation.
type SSLDataSource struct {
	client *porkbun.Client
}

func (d *SSLDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ssl"
}

func (d *SSLDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Retrieve SSL certificate information for domains using Porkbun's free SSL certificates.\n\n" +
			"Terraform stores the private key in state. To keep it out of state, use the `porkbun_ssl` ephemeral resource with Terraform 1.10 or later.",
		Attributes: map[string]schema.Attribute{
			"domain": schema.StringAttribute{
				MarkdownDescription: "The domain name for which to retrieve SSL certificate information.",
				Required:            true,
			},
			"certificate_chain": schema.StringAttribute{
				MarkdownDescription: "The complete certificate chain.",
				Computed:            true,
			},
			"private_key": schema.StringAttribute{
				MarkdownDescription: "The private key.",
				Computed:            true,
				Sensitive:           true,
			},
			"public_key": schema.StringAttribute{
				MarkdownDescription: "The public key.",
				Computed:            true,
			},
		},
	}
}

func (d *SSLDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = getPorkbunClient(req.ProviderData, &resp.Diagnostics)
}

func (d *SSLDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	data := retrieveSSL(ctx, d.client, req.Config, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
