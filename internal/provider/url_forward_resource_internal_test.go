package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/tuzzmaniandevil/porkbun-go"
)

func fwd(id, subdomain, location string) porkbun.URLForwardRecord {
	return porkbun.URLForwardRecord{
		ID:        id,
		Subdomain: subdomain,
		Location:  location,
	}
}

func TestFindNewURLForward(t *testing.T) {
	want := &porkbun.URLForward{Subdomain: "www", Location: "https://new.example"}

	tests := []struct {
		name   string
		before []porkbun.URLForwardRecord
		after  []porkbun.URLForwardRecord
		wantID string
		wantOK bool
	}{
		{
			name:   "ignores pre-existing forward on the same subdomain",
			before: []porkbun.URLForwardRecord{fwd("1", "www", "https://old.example")},
			after:  []porkbun.URLForwardRecord{fwd("1", "www", "https://old.example"), fwd("2", "www", "https://new.example")},
			wantID: "2", wantOK: true,
		},
		{
			name:   "prefers the exact match among new forwards",
			after:  []porkbun.URLForwardRecord{fwd("3", "www", "https://other.example"), fwd("4", "www", "https://new.example")},
			wantID: "4", wantOK: true,
		},
		{
			name:   "rejects a different destination on the same subdomain",
			after:  []porkbun.URLForwardRecord{fwd("5", "www", "https://new.example/")},
			wantOK: false,
		},
		{
			name:   "ambiguous without an exact match",
			after:  []porkbun.URLForwardRecord{fwd("6", "www", "https://a.example"), fwd("7", "www", "https://b.example")},
			wantOK: false,
		},
		{
			name:  "two identical new forwards",
			after: []porkbun.URLForwardRecord{fwd("9", "www", want.Location), fwd("10", "www", want.Location)},
		},
		{
			name:  "same destination but different type",
			after: []porkbun.URLForwardRecord{{ID: "11", Subdomain: "www", Location: want.Location, Type: porkbun.Masked}},
		},
		{
			name:   "nothing new",
			before: []porkbun.URLForwardRecord{fwd("1", "www", "https://new.example")},
			after:  []porkbun.URLForwardRecord{fwd("1", "www", "https://new.example")},
			wantOK: false,
		},
		{
			name:   "new forward on another subdomain",
			after:  []porkbun.URLForwardRecord{fwd("8", "blog", "https://new.example")},
			wantOK: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotID, gotOK := findNewURLForward(tt.before, tt.after, want)
			if gotID != tt.wantID || gotOK != tt.wantOK {
				t.Errorf("findNewURLForward() = (%q, %v), want (%q, %v)", gotID, gotOK, tt.wantID, tt.wantOK)
			}
		})
	}
}

func TestURLForwardResource_CreateAndRefresh(t *testing.T) {
	for _, tc := range []struct {
		name, configured, relative string
	}{
		{"relative", "www", "www"},
		{"qualified", "www.example.com", "www"},
		{"trailing dot", "www.", "www"},
		{"mixed case", "WWW.Example.COM.", "www"},
		{"apex", "example.com.", ""},
		{"empty", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			var writes atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				switch req.URL.Path {
				case "/domain/addUrlForward/example.com":
					var body porkbun.URLForward
					if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
						t.Error(err)
					}
					if !strings.EqualFold(body.Subdomain, tc.relative) {
						t.Errorf("sent subdomain %q, want %q", body.Subdomain, tc.relative)
					}
					writes.Add(1)
					_, _ = w.Write([]byte(`{"status":"SUCCESS"}`))
				case "/domain/getUrlForwarding/example.com":
					if writes.Load() == 0 {
						_, _ = w.Write([]byte(`{"status":"SUCCESS","forwards":[]}`))
						return
					}
					_, _ = fmt.Fprintf(w, `{"status":"SUCCESS","forwards":[{"id":"42","subdomain":%q,"location":"https://example.org","type":"temporary","includePath":"yes","wildcard":"no"}]}`, tc.relative)
				default:
					t.Errorf("unexpected path %s", req.URL.Path)
				}
			}))
			defer srv.Close()
			r := URLForwardResource{client: porkbun.NewClient(&porkbun.Options{BaseURL: srv.URL})}
			var schema resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schema)
			plan := tfsdk.Plan{Schema: schema.Schema}
			data := URLForwardResourceModel{
				Domain: types.StringValue("example.com"), Subdomain: types.StringValue(tc.configured),
				Location: types.StringValue("https://example.org"), Type: types.StringValue("temporary"),
				IncludePath: types.BoolValue(true), Wildcard: types.BoolValue(false), ID: types.StringUnknown(),
			}
			if diags := plan.Set(ctx, &data); diags.HasError() {
				t.Fatal(diags)
			}
			create := resource.CreateResponse{State: tfsdk.State{Schema: schema.Schema}}
			r.Create(ctx, resource.CreateRequest{Plan: plan}, &create)
			if create.Diagnostics.HasError() {
				t.Fatal(create.Diagnostics)
			}
			read := resource.ReadResponse{State: create.State}
			r.Read(ctx, resource.ReadRequest{State: create.State}, &read)
			if read.Diagnostics.HasError() {
				t.Fatal(read.Diagnostics)
			}
			data.ID = types.StringValue("42")
			if diags := plan.Set(ctx, &data); diags.HasError() {
				t.Fatal(diags)
			}
			if writes.Load() != 1 || !create.State.Raw.Equal(plan.Raw) || !read.State.Raw.Equal(plan.Raw) {
				t.Fatalf("expected one write and stable state, got %d writes, create %v, read %v", writes.Load(), create.State.Raw, read.State.Raw)
			}
		})
	}
}

func TestURLForwardResource_PostCreateLookupFailure(t *testing.T) {
	for _, tc := range []struct {
		name, body, detail string
	}{
		{"not found", `{"status":"SUCCESS","forwards":[]}`, "no unique new forward"},
		{"API error", `{"status":"ERROR","code":"IP_NOT_ALLOWED","message":"denied"}`, "IP_NOT_ALLOWED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var writes atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				if req.URL.Path == "/domain/addUrlForward/example.com" {
					writes.Add(1)
					_, _ = w.Write([]byte(`{"status":"SUCCESS"}`))
				} else if writes.Load() == 0 {
					_, _ = w.Write([]byte(`{"status":"SUCCESS","forwards":[]}`))
				} else {
					_, _ = w.Write([]byte(tc.body))
				}
			}))
			defer srv.Close()
			r := URLForwardResource{client: porkbun.NewClient(&porkbun.Options{BaseURL: srv.URL})}
			_, err := r.createURLForward(t.Context(), &URLForwardResourceModel{Domain: types.StringValue("example.com")})
			if writes.Load() != 1 || err == nil || !strings.Contains(err.Error(), tc.detail) || !strings.Contains(err.Error(), "example.com:<forward_id>") {
				t.Fatalf("expected one write and recovery instructions, got %d writes, %v", writes.Load(), err)
			}
		})
	}
}
