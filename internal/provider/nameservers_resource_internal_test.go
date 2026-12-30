package provider

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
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
			diags := state.Set(ctx, &DomainNameserversResourceModel{Domain: types.StringValue("example.com"), Nameservers: []string{"A.example.", "b.example"}})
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
			if !slices.Equal(got.Nameservers, tc.want) {
				t.Fatalf("got %v, want %v", got.Nameservers, tc.want)
			}
		})
	}
}

func TestDomainNameserversResource_Writes(t *testing.T) {
	for _, action := range []string{"create", "update"} {
		t.Run(action, func(t *testing.T) {
			ctx := t.Context()
			data := DomainNameserversResourceModel{Domain: types.StringValue("example.com"), Nameservers: []string{"B.example.", "a.example"}}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				var body struct {
					NS []string `json:"ns"`
				}
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if req.URL.Path != "/domain/updateNs/example.com" || !slices.Equal(body.NS, data.Nameservers) {
					t.Errorf("unexpected request %s %v", req.URL.Path, body.NS)
				}
				_, _ = w.Write([]byte(`{"status":"SUCCESS"}`))
			}))
			defer srv.Close()
			r := DomainNameserversResource{client: porkbun.NewClient(&porkbun.Options{BaseURL: srv.URL})}
			var schema resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schema)
			var ids resource.IdentitySchemaResponse
			r.IdentitySchema(ctx, resource.IdentitySchemaRequest{}, &ids)
			identity := tfsdk.ResourceIdentity{Schema: ids.IdentitySchema}
			plan := tfsdk.Plan{Schema: schema.Schema}
			diags := plan.Set(ctx, &data)
			if diags.HasError() {
				t.Fatal(diags)
			}
			state := tfsdk.State{Schema: schema.Schema}
			if action == "create" {
				resp := resource.CreateResponse{State: state, Identity: &identity}
				r.Create(ctx, resource.CreateRequest{Plan: plan}, &resp)
				diags.Append(resp.Diagnostics...)
				state = resp.State
			} else {
				resp := resource.UpdateResponse{State: state, Identity: &identity}
				r.Update(ctx, resource.UpdateRequest{Plan: plan}, &resp)
				diags.Append(resp.Diagnostics...)
				state = resp.State
			}
			var id nameserversIdentity
			diags.Append(identity.Get(ctx, &id)...)
			if diags.HasError() || !state.Raw.Equal(plan.Raw) || !id.Domain.Equal(data.Domain) {
				t.Fatalf("unexpected state %v, identity %v, diagnostics %v", state.Raw, id, diags)
			}
		})
	}
}
