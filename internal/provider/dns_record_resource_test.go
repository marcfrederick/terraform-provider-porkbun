package provider

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	framework "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/tuzzmaniandevil/porkbun-go"
)

func TestAccDNSRecordResource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: testAccDNSRecordResourceConfig("acctest", "content", porkbun.TXT, 3600, 0),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"porkbun_dns_record.test",
						tfjsonpath.New("id"),
						knownvalue.Int64Func(func(v int64) error {
							if v == 0 {
								return fmt.Errorf("ID must not be 0")
							}
							return nil
						}),
					),
					statecheck.ExpectKnownValue(
						"porkbun_dns_record.test",
						tfjsonpath.New("domain"),
						knownvalue.StringExact(testAccDomain()),
					),
					statecheck.ExpectKnownValue(
						"porkbun_dns_record.test",
						tfjsonpath.New("subdomain"),
						knownvalue.StringExact("acctest"),
					),
					statecheck.ExpectKnownValue(
						"porkbun_dns_record.test",
						tfjsonpath.New("type"),
						knownvalue.StringExact("TXT"),
					),
					statecheck.ExpectKnownValue(
						"porkbun_dns_record.test",
						tfjsonpath.New("content"),
						knownvalue.StringExact("content"),
					),
					statecheck.ExpectKnownValue(
						"porkbun_dns_record.test",
						tfjsonpath.New("ttl"),
						knownvalue.Int64Exact(3600),
					),
					statecheck.ExpectKnownValue(
						"porkbun_dns_record.test",
						tfjsonpath.New("prio"),
						knownvalue.Int64Exact(0),
					),
					statecheck.ExpectKnownValue(
						"porkbun_dns_record.test",
						tfjsonpath.New("notes"),
						knownvalue.StringExact(""),
					),
				},
			},
			// Generated configuration must import without proposing changes.
			{
				ResourceName:        "porkbun_dns_record.test",
				ImportState:         true,
				ImportStateKind:     resource.ImportBlockWithID,
				GenerateConfig:      true,
				ImportStateIdPrefix: fmt.Sprintf("%s:", testAccDomain()),
			},
			// ImportState testing
			{
				ResourceName:        "porkbun_dns_record.test",
				ImportStateIdPrefix: fmt.Sprintf("%s:", testAccDomain()),
				ImportState:         true,
				ImportStateVerify:   true,
			},
			// Update and Read testing
			{
				Config: testAccDNSRecordResourceConfig("acctest", "updated content", porkbun.TXT, 3601, 10),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"porkbun_dns_record.test",
						tfjsonpath.New("content"),
						knownvalue.StringExact("updated content"),
					),
					statecheck.ExpectKnownValue(
						"porkbun_dns_record.test",
						tfjsonpath.New("ttl"),
						knownvalue.Int64Exact(3601),
					),
					statecheck.ExpectKnownValue(
						"porkbun_dns_record.test",
						tfjsonpath.New("prio"),
						knownvalue.Int64Exact(10),
					),
				},
			},
		},
	})
}

func TestAccDNSRecordResource_ResetMXPriority(t *testing.T) {
	subdomain := "acctest-mx-" + acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum)
	step := func(priority int) resource.TestStep {
		return resource.TestStep{
			Config: testAccDNSRecordResourceConfig(subdomain, "mail.example.com", porkbun.MX, 600, priority),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("porkbun_dns_record.test", tfjsonpath.New("prio"), knownvalue.Int64Exact(int64(priority))),
			},
		}
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps:                    []resource.TestStep{step(20), step(0)},
	})
}

func testAccDNSRecordResourceConfig(subdomain, content string, recordType porkbun.DNSRecordType, ttl, prio int) string {
	return fmt.Sprintf(`
resource "porkbun_dns_record" "test" {
  domain    = %[1]q
  subdomain = %[2]q
  type      = %[3]q	
  content   = %[4]q
  ttl       = %[5]d
  prio      = %[6]d
}
`, testAccDomain(), subdomain, recordType, content, ttl, prio)
}

func TestDNSRecordResource_subdomainFromDomain(t *testing.T) {
	type args struct {
		name   string
		domain string
	}
	tests := []struct {
		name    string
		args    args
		want    string
		wantErr bool
	}{
		{"simple", args{"example.com", "example.com"}, "", false},
		{"subdomain", args{"foo.example.com", "example.com"}, "foo", false},
		{"multiple subdomains", args{"foo.bar.example.com", "example.com"}, "foo.bar", false},
		{"wildcard", args{"*.example.com", "example.com"}, "*", false},
		{"multi-label tld apex", args{"example.co.uk", "example.co.uk"}, "", false},
		{"multi-label tld subdomain", args{"www.example.co.uk", "example.co.uk"}, "www", false},
		{"case insensitive", args{"WWW.Example.COM", "example.com"}, "WWW", false},
		{"trailing dot", args{"www.example.com.", "example.com"}, "www", false},
		{"other domain", args{"www.example.org", "example.com"}, "", true},
		{"suffix without dot boundary", args{"badexample.com", "example.com"}, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &DNSRecordResource{}
			got, err := r.subdomainFromDomain(tt.args.name, tt.args.domain)
			if (err != nil) != tt.wantErr {
				t.Errorf("subdomainFromDomain() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if got != tt.want {
				t.Errorf("subdomainFromDomain() got = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDNSRecordResource_getDNSRecord(t *testing.T) {
	for _, tc := range []struct {
		code    string
		wantErr bool
	}{
		{"INVALID_RECORD_ID", false},
		{"IP_NOT_ALLOWED", true},
	} {
		t.Run(tc.code, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = fmt.Fprintf(w, `{"status":"ERROR","code":%q,"message":"lookup failed"}`, tc.code)
			}))
			defer srv.Close()
			r := DNSRecordResource{client: porkbun.NewClient(&porkbun.Options{BaseURL: srv.URL})}
			record, found, err := r.getDNSRecord(t.Context(), "example.com", 42)
			if record != nil || found || (err != nil) != tc.wantErr {
				t.Fatalf("record=%v found=%v err=%v", record, found, err)
			}
		})
	}
}

func TestDNSRecordResource_duplicateRecordDetail(t *testing.T) {
	const record = `{"id":42,"type":"MX","name":"example.co.uk","content":"mail.example.com","prio":10}`
	for _, tc := range []struct {
		name, body, want string
	}{
		{"apex", `{"status":"SUCCESS","records":[` + record + `]}`, "example.co.uk:42"},
		{"ambiguous", `{"status":"SUCCESS","records":[` + record + "," + strings.Replace(record, "42", "43", 1) + `]}`, "<domain>:<record_id>"},
		{"different priority", `{"status":"SUCCESS","records":[` + strings.Replace(record, "10", "20", 1) + `]}`, "<domain>:<record_id>"},
		{"lookup failed", `{"status":"ERROR","message":"lookup failed"}`, "<domain>:<record_id>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			r := DNSRecordResource{client: porkbun.NewClient(&porkbun.Options{BaseURL: srv.URL})}
			got := r.duplicateRecordDetail(t.Context(), "example.co.uk", porkbun.DNSRecord{Type: porkbun.MX, Content: "mail.example.com", Prio: 10})
			if !strings.Contains(got, tc.want) {
				t.Fatalf("got %q, want import ID %q", got, tc.want)
			}
		})
	}
}

func TestDNSRecordResource_ReadInvalidRecordID(t *testing.T) {
	for _, tc := range []struct {
		name, record string
	}{
		{"mismatch", `{"id":43,"name":"www.example.com"}`},
		{"missing", `{"name":"www.example.com"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, state := testDNSRecordState(t, `{"status":"SUCCESS","records":[`+tc.record+`]}`)
			resp := framework.ReadResponse{State: state}
			r.Read(t.Context(), framework.ReadRequest{State: state}, &resp)
			if !resp.Diagnostics.HasError() || !resp.State.Raw.Equal(state.Raw) {
				t.Fatalf("expected error and unchanged state, got %v, %v", resp.Diagnostics, resp.State.Raw)
			}
		})
	}
}

func TestDNSRecordResource_Delete(t *testing.T) {
	for _, tc := range []struct {
		code    string
		wantErr bool
	}{
		{"INVALID_RECORD_ID", false},
		{"IP_NOT_ALLOWED", true},
	} {
		t.Run(tc.code, func(t *testing.T) {
			r, state := testDNSRecordState(t, fmt.Sprintf(`{"status":"ERROR","code":%q,"message":"delete failed"}`, tc.code))
			var resp framework.DeleteResponse
			r.Delete(t.Context(), framework.DeleteRequest{State: state}, &resp)
			if resp.Diagnostics.HasError() != tc.wantErr {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}
		})
	}
}

func testDNSRecordState(t *testing.T, body string) (*DNSRecordResource, tfsdk.State) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	r := &DNSRecordResource{client: porkbun.NewClient(&porkbun.Options{BaseURL: srv.URL})}
	var schema framework.SchemaResponse
	r.Schema(t.Context(), framework.SchemaRequest{}, &schema)
	resp := framework.ImportStateResponse{State: tfsdk.State{Schema: schema.Schema}}
	r.ImportState(t.Context(), framework.ImportStateRequest{ID: "example.com:42"}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	return r, resp.State
}
