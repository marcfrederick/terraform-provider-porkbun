package provider

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/tuzzmaniandevil/porkbun-go"
)

func TestSSL_Retrieve(t *testing.T) {
	ctx := t.Context()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ssl/retrieve/example.com" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"status":"SUCCESS","certificatechain":"chain","privatekey":"private","publickey":"public"}`))
	}))
	defer srv.Close()
	client := porkbun.NewClient(&porkbun.Options{BaseURL: srv.URL})
	d := SSLDataSource{client: client}
	r := SSLEphemeralResource{client: client}
	var ds datasource.SchemaResponse
	var es ephemeral.SchemaResponse
	d.Schema(ctx, datasource.SchemaRequest{}, &ds)
	r.Schema(ctx, ephemeral.SchemaRequest{}, &es)

	input := sslModel{Domain: types.StringValue("example.com")}
	state := tfsdk.State{Schema: ds.Schema}
	if diags := state.Set(ctx, &input); diags.HasError() {
		t.Fatal(diags)
	}
	read := datasource.ReadResponse{State: state}
	d.Read(ctx, datasource.ReadRequest{Config: tfsdk.Config(state)}, &read)
	open := ephemeral.OpenResponse{Result: tfsdk.EphemeralResultData{Schema: es.Schema}}
	r.Open(ctx, ephemeral.OpenRequest{Config: tfsdk.Config{Schema: es.Schema, Raw: state.Raw}}, &open)
	if read.Diagnostics.HasError() || open.Diagnostics.HasError() {
		t.Fatal(read.Diagnostics, open.Diagnostics)
	}
	want := sslModel{Domain: input.Domain, CertificateChain: types.StringValue("chain"), PrivateKey: types.StringValue("private"), PublicKey: types.StringValue("public")}
	if diags := state.Set(ctx, &want); diags.HasError() {
		t.Fatal(diags)
	}
	if !read.State.Raw.Equal(state.Raw) || !open.Result.Raw.Equal(state.Raw) {
		t.Fatal("expected the certificate and both keys in the data source and ephemeral result")
	}
}
