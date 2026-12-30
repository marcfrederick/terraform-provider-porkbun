package provider

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/tuzzmaniandevil/porkbun-go"
)

func testGlueRecordResource(t *testing.T, handler http.HandlerFunc) (*GlueRecordResource, tfsdk.State) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	r := &GlueRecordResource{client: porkbun.NewClient(&porkbun.Options{BaseURL: srv.URL})}
	var schema resource.SchemaResponse
	r.Schema(t.Context(), resource.SchemaRequest{}, &schema)
	return r, tfsdk.State{Schema: schema.Schema}
}

func TestGlueRecordResource_Writes(t *testing.T) {
	for _, tc := range []struct {
		action string
		ips    []string
	}{
		{"createGlue", []string{"192.0.2.1", "2001:db8::1"}},
		{"updateGlue", []string{"192.0.2.2"}},
		{"deleteGlue", nil},
	} {
		t.Run(tc.action, func(t *testing.T) {
			ctx := t.Context()
			var calls atomic.Int32
			r, state := testGlueRecordResource(t, func(w http.ResponseWriter, req *http.Request) {
				calls.Add(1)
				if req.URL.Path != "/domain/"+tc.action+"/example.com/ns1" {
					t.Errorf("unexpected path %s", req.URL.Path)
				}
				var body struct {
					IPs []string `json:"ips"`
				}
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				slices.Sort(body.IPs)
				if !slices.Equal(body.IPs, tc.ips) {
					t.Errorf("got ips %v, want %v", body.IPs, tc.ips)
				}
				_, _ = w.Write([]byte(`{"status":"SUCCESS"}`))
			})
			ips, diags := types.SetValueFrom(ctx, types.StringType, tc.ips)
			diags.Append(state.Set(ctx, &GlueRecordResourceModel{
				Domain: types.StringValue("example.com"), Subdomain: types.StringValue("ns1"), IPs: ips,
			})...)
			if diags.HasError() {
				t.Fatal(diags)
			}
			plan := tfsdk.Plan(state)
			got := tfsdk.State{Schema: state.Schema}
			var schema resource.IdentitySchemaResponse
			r.IdentitySchema(ctx, resource.IdentitySchemaRequest{}, &schema)
			identity := tfsdk.ResourceIdentity{Schema: schema.IdentitySchema}
			switch tc.action {
			case "createGlue":
				resp := resource.CreateResponse{State: got, Identity: &identity}
				r.Create(ctx, resource.CreateRequest{Plan: plan}, &resp)
				diags.Append(resp.Diagnostics...)
				got = resp.State
			case "updateGlue":
				resp := resource.UpdateResponse{State: got, Identity: &identity}
				r.Update(ctx, resource.UpdateRequest{Plan: plan}, &resp)
				diags.Append(resp.Diagnostics...)
				got = resp.State
			case "deleteGlue":
				var resp resource.DeleteResponse
				r.Delete(ctx, resource.DeleteRequest{State: state}, &resp)
				diags.Append(resp.Diagnostics...)
			}
			if diags.HasError() {
				t.Fatal(diags)
			}
			if calls.Load() != 1 {
				t.Fatalf("expected one write, got %d", calls.Load())
			}
			if tc.ips == nil {
				return
			}
			if !got.Raw.Equal(plan.Raw) {
				t.Fatalf("state %v does not match plan %v", got.Raw, plan.Raw)
			}
			var key glueRecordIdentity
			if d := identity.Get(ctx, &key); d.HasError() {
				t.Fatal(d)
			}
			if key.Domain.ValueString() != "example.com" || key.Subdomain.ValueString() != "ns1" {
				t.Fatalf("unexpected identity: %v", key)
			}
		})
	}
}

func TestGlueRecordResource_Read(t *testing.T) {
	const hosts = `{"status":"SUCCESS","hosts":[["ns2.example.com",{"v4":["192.0.2.2"]}],["NS1.Example.com.",{"v4":["192.0.2.1"],"v6":["2001:db8:0:0:0:0:0:1"]}]]}`
	for _, tc := range []struct {
		name, body  string
		prior, want []string
		wantError   bool
	}{
		{"import", hosts, nil, []string{"192.0.2.1", "2001:db8::1"}, false},
		{"equivalent", hosts, []string{"2001:0DB8::1", "192.0.2.1"}, []string{"2001:0DB8::1", "192.0.2.1"}, false},
		{"drift", hosts, []string{"192.0.2.3"}, []string{"192.0.2.1", "2001:db8::1"}, false},
		{"missing host", `{"status":"SUCCESS","hosts":[["ns2.example.com",{"v4":["192.0.2.2"]}]]}`, nil, nil, false},
		{"missing domain", `{"status":"ERROR","code":"DOMAIN_NOT_FOUND","message":"not found"}`, nil, nil, false},
		{"api error", `{"status":"ERROR","code":"ACCESS_DENIED","message":"denied"}`, nil, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			r, state := testGlueRecordResource(t, func(w http.ResponseWriter, req *http.Request) {
				if req.URL.Path != "/domain/getGlue/example.com" {
					t.Errorf("unexpected path %s", req.URL.Path)
				}
				_, _ = w.Write([]byte(tc.body))
			})
			imported := resource.ImportStateResponse{State: state}
			r.ImportState(ctx, resource.ImportStateRequest{ID: "example.com:ns1"}, &imported)
			if imported.Diagnostics.HasError() {
				t.Fatal(imported.Diagnostics)
			}
			state = imported.State
			if tc.prior != nil {
				if d := state.SetAttribute(ctx, path.Root("ips"), tc.prior); d.HasError() {
					t.Fatal(d)
				}
			}
			resp := resource.ReadResponse{State: state}
			r.Read(ctx, resource.ReadRequest{State: state}, &resp)
			if resp.Diagnostics.HasError() != tc.wantError {
				t.Fatalf("unexpected diagnostics %v", resp.Diagnostics)
			}
			if tc.wantError {
				if !resp.State.Raw.Equal(state.Raw) {
					t.Fatal("state changed after API error")
				}
				return
			}
			if tc.want == nil {
				if !resp.State.Raw.IsNull() {
					t.Fatal("missing record should be removed from state")
				}
				return
			}
			var got GlueRecordResourceModel
			if d := resp.State.Get(ctx, &got); d.HasError() {
				t.Fatal(d)
			}
			want, d := types.SetValueFrom(ctx, types.StringType, tc.want)
			if d.HasError() || !got.IPs.Equal(want) {
				t.Fatalf("got %s, want %s", got.IPs, want)
			}
		})
	}
}

func TestGlueRecordResource_InvalidImport(t *testing.T) {
	for _, id := range []string{"example.com", ":ns1", "example.com:", "example.com:ns1:extra", "example.com: "} {
		var resp resource.ImportStateResponse
		r := GlueRecordResource{}
		r.ImportState(t.Context(), resource.ImportStateRequest{ID: id}, &resp)
		if !resp.Diagnostics.HasError() {
			t.Errorf("accepted invalid import ID %q", id)
		}
	}
}

func TestGlueRecordResource_ValidateIPs(t *testing.T) {
	for _, tc := range []struct {
		name      string
		values    []attr.Value
		wantError bool
	}{
		{"dual stack", []attr.Value{types.StringValue("1.1.1.1"), types.StringValue("2606:4700:4700::1111")}, false},
		{"documentation IPv4", []attr.Value{types.StringValue("192.0.2.1")}, true},
		{"documentation IPv6", []attr.Value{types.StringValue("2001:db8::1")}, true},
		{"mapped documentation IPv4", []attr.Value{types.StringValue("::ffff:203.0.113.1")}, true},
		{"private", []attr.Value{types.StringValue("10.0.0.1")}, true},
		{"loopback", []attr.Value{types.StringValue("::1")}, true},
		{"unknown", []attr.Value{types.StringUnknown()}, false},
		{"null", []attr.Value{types.StringNull()}, true},
		{"invalid", []attr.Value{types.StringValue("example.com")}, true},
		{"prefix", []attr.Value{types.StringValue("192.0.2.1/24")}, true},
		{"zone", []attr.Value{types.StringValue("fe80::1%en0")}, true},
		{"duplicate", []attr.Value{types.StringValue("2606:4700:4700::1111"), types.StringValue("2606:4700:4700:0::1111")}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := validator.SetRequest{Path: path.Root("ips"), ConfigValue: types.SetValueMust(types.StringType, tc.values)}
			var resp validator.SetResponse
			glueIPsValidator{}.ValidateSet(t.Context(), req, &resp)
			if resp.Diagnostics.HasError() != tc.wantError {
				t.Fatalf("unexpected diagnostics %v", resp.Diagnostics)
			}
		})
	}
}
