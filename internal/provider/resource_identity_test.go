package provider

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/tuzzmaniandevil/porkbun-go"
)

type identityResource interface {
	resource.ResourceWithIdentity
	resource.ResourceWithImportState
	resource.ResourceWithConfigure
}

func TestResourceIdentity_ImportAndRefresh(t *testing.T) {
	domain := types.StringValue("example.com")
	for _, tc := range []struct {
		name              string
		resource          identityResource
		id                string
		identity, invalid any
		body              string
	}{
		{
			"dns_record", &DNSRecordResource{}, "example.com:42",
			dnsRecordIdentity{Domain: domain, ID: types.Int64Value(42)},
			dnsRecordIdentity{Domain: domain, ID: types.Int64Value(0)},
			`{"status":"SUCCESS","records":[{"id":42,"name":"www.example.com","type":"A","content":"192.0.2.1","ttl":600}]}`,
		},
		{
			"dnssec_record", &DNSSECRecordResource{}, "example.com:64087",
			dnssecRecordIdentity{Domain: domain, KeyTag: types.StringValue("64087")},
			dnssecRecordIdentity{Domain: domain, KeyTag: types.StringValue(" ")},
			`{"status":"SUCCESS","records":{"64087":{"alg":"13","digestType":"2","digest":"abcd"}}}`,
		},
		{
			"glue_record", &GlueRecordResource{}, "example.com:ns1",
			glueRecordIdentity{Domain: domain, Subdomain: types.StringValue("ns1")},
			glueRecordIdentity{Domain: domain, Subdomain: types.StringValue("bad:host")},
			`{"status":"SUCCESS","hosts":[["ns1.example.com",{"v4":["1.1.1.1"]}]]}`,
		},
		{
			"nameservers", &DomainNameserversResource{}, "example.com",
			nameserversIdentity{Domain: domain},
			nameserversIdentity{Domain: types.StringValue("")},
			`{"status":"SUCCESS","ns":["ns1.example.com"]}`,
		},
		{
			"url_forward", &URLForwardResource{}, "example.com:123",
			urlForwardIdentity{Domain: domain, ID: types.StringValue("123")},
			urlForwardIdentity{Domain: domain, ID: types.StringNull()},
			`{"status":"SUCCESS","forwards":[{"id":"123","location":"https://example.org"}]}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			r := tc.resource
			var schema resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schema)
			var identitySchema resource.IdentitySchemaResponse
			r.IdentitySchema(ctx, resource.IdentitySchemaRequest{}, &identitySchema)
			empty := tfsdk.ResourceIdentity{
				Schema: identitySchema.IdentitySchema,
				Raw:    tftypes.NewValue(identitySchema.IdentitySchema.Type().TerraformType(ctx), nil),
			}
			want := empty
			if diags := want.Set(ctx, tc.identity); diags.HasError() {
				t.Fatal(diags)
			}
			invalid := empty
			if diags := invalid.Set(ctx, tc.invalid); diags.HasError() {
				t.Fatal(diags)
			}
			importState := func(req resource.ImportStateRequest) resource.ImportStateResponse {
				identity := empty
				resp := resource.ImportStateResponse{State: tfsdk.State{Schema: schema.Schema}, Identity: &identity}
				r.ImportState(ctx, req, &resp)
				return resp
			}
			if resp := importState(resource.ImportStateRequest{Identity: &invalid}); !resp.Diagnostics.HasError() {
				t.Fatal("accepted invalid identity")
			}
			legacy := importState(resource.ImportStateRequest{ID: tc.id, Identity: &empty})
			structured := importState(resource.ImportStateRequest{Identity: &want})
			for _, resp := range []resource.ImportStateResponse{legacy, structured} {
				if resp.Diagnostics.HasError() {
					t.Fatal(resp.Diagnostics)
				}
				if !resp.Identity.Raw.Equal(want.Raw) {
					t.Fatalf("import identity %v, want %v", resp.Identity.Raw, want.Raw)
				}
			}
			if !legacy.State.Raw.Equal(structured.State.Raw) {
				t.Fatalf("import states differ: %v and %v", legacy.State.Raw, structured.State.Raw)
			}

			// Refresh state written before the provider supported identities.
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(tc.body)) }))
			defer srv.Close()
			client := porkbun.NewClient(&porkbun.Options{BaseURL: srv.URL})
			var configured resource.ConfigureResponse
			r.Configure(ctx, resource.ConfigureRequest{ProviderData: client}, &configured)
			if configured.Diagnostics.HasError() {
				t.Fatal(configured.Diagnostics)
			}
			read := resource.ReadResponse{State: legacy.State, Identity: &empty}
			r.Read(ctx, resource.ReadRequest{State: legacy.State}, &read)
			if read.Diagnostics.HasError() {
				t.Fatal(read.Diagnostics)
			}
			if !read.Identity.Raw.Equal(want.Raw) {
				t.Fatalf("refresh identity %v, want %v", read.Identity.Raw, want.Raw)
			}
		})
	}
}
