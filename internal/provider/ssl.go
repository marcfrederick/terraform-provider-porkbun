package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/tuzzmaniandevil/porkbun-go"
)

type sslModel struct {
	Domain           types.String `tfsdk:"domain"`
	CertificateChain types.String `tfsdk:"certificate_chain"`
	PrivateKey       types.String `tfsdk:"private_key"`
	PublicKey        types.String `tfsdk:"public_key"`
}

func retrieveSSL(ctx context.Context, client *porkbun.Client, config tfsdk.Config, diags *diag.Diagnostics) sslModel {
	var data sslModel
	diags.Append(config.Get(ctx, &data)...)
	if diags.HasError() {
		return data
	}

	resp, err := client.SSL.Retrieve(ctx, data.Domain.ValueString())
	if err != nil {
		addAPIDiagnostics(diags, "Unable to retrieve SSL data", err)
		return data
	}
	data.CertificateChain = types.StringValue(resp.CertificateChain)
	data.PrivateKey = types.StringValue(resp.PrivateKey)
	data.PublicKey = types.StringValue(resp.PublicKey)
	return data
}
