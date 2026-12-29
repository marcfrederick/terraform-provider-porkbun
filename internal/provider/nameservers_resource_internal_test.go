package provider

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/tuzzmaniandevil/porkbun-go"
)

func TestSameNameserverSet(t *testing.T) {
	tests := []struct {
		name string
		a, b []string
		want bool
	}{
		{"identical", []string{"a.ns.example", "b.ns.example"}, []string{"a.ns.example", "b.ns.example"}, true},
		{"reordered", []string{"a.ns.example", "b.ns.example"}, []string{"b.ns.example", "a.ns.example"}, true},
		{"case and trailing dot", []string{"A.NS.example."}, []string{"a.ns.example"}, true},
		{"different", []string{"a.ns.example"}, []string{"c.ns.example"}, false},
		{"subset", []string{"a.ns.example", "b.ns.example"}, []string{"a.ns.example"}, false},
		{"both empty", nil, []string{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sameNameserverSet(tt.a, tt.b); got != tt.want {
				t.Errorf("sameNameserverSet() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDomainNameserversResource_Read(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       []string
	}{
		{"equivalent", `{"status":"SUCCESS","ns":["b.example","a.example"]}`, []string{"A.example.", "b.example"}},
		{"changed", `{"status":"SUCCESS","ns":["c.example","b.example"]}`, []string{"c.example", "b.example"}},
		{"domain missing", `{"status":"ERROR","code":"DOMAIN_NOT_FOUND","message":"not found"}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(tc.body)) }))
			defer srv.Close()
			r := DomainNameserversResource{client: porkbun.NewClient(&porkbun.Options{BaseURL: srv.URL})}
			var schema resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schema)
			state := tfsdk.State{Schema: schema.Schema}
			ns, diags := types.ListValueFrom(ctx, types.StringType, []string{"A.example.", "b.example"})
			diags.Append(state.Set(ctx, &DomainNameserversResourceModel{Domain: types.StringValue("example.com"), Nameservers: ns})...)
			if diags.HasError() {
				t.Fatal(diags)
			}
			resp := resource.ReadResponse{State: state}
			r.Read(ctx, resource.ReadRequest{State: state}, &resp)
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			if tc.want == nil {
				if !resp.State.Raw.IsNull() {
					t.Fatal("expected missing domain to be removed from state")
				}
				return
			}
			var got DomainNameserversResourceModel
			if d := resp.State.Get(ctx, &got); d.HasError() {
				t.Fatal(d)
			}
			want, d := types.ListValueFrom(ctx, types.StringType, tc.want)
			if d.HasError() || !got.Nameservers.Equal(want) {
				t.Fatalf("got %s, want %s", got.Nameservers, want)
			}
		})
	}
}
