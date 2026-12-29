package provider

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/tuzzmaniandevil/porkbun-go"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccDomainsDataSource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccDomainsDataSourceConfig,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(
						"data.porkbun_domains.test",
						tfjsonpath.New("domains"),
						knownvalue.SetPartial([]knownvalue.Check{
							knownvalue.ObjectPartial(map[string]knownvalue.Check{
								"domain": knownvalue.StringExact(testAccDomain()),
							}),
						}),
					),
				},
			},
		},
	})
}

const testAccDomainsDataSourceConfig = `data "porkbun_domains" "test" {}`

func TestDomainsDataSource_IncludeLabels(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value types.Bool
		want  porkbun.YesNo
	}{
		{"omitted", types.BoolNull(), porkbun.Yes},
		{"enabled", types.BoolValue(true), porkbun.Yes},
		{"disabled", types.BoolValue(false), porkbun.No},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var opts porkbun.DomainListOptions
				if err := json.NewDecoder(r.Body).Decode(&opts); err != nil {
					t.Error(err)
					http.Error(w, "bad request", 400)
					return
				}
				if opts.IncludeLabels != tc.want {
					t.Errorf("includeLabels = %q, want %q", opts.IncludeLabels, tc.want)
				}
				if opts.Start != nil && *opts.Start == 0 {
					_, _ = w.Write([]byte(`{"status":"SUCCESS","domains":[{"domain":"example.com"}]}`))
					return
				}
				_, _ = w.Write([]byte(`{"status":"SUCCESS","domains":[]}`))
			}))
			defer server.Close()
			client := porkbun.NewClient(&porkbun.Options{BaseURL: server.URL})
			domains, err := listDomains(t.Context(), client, tc.value)
			if err != nil || len(domains) != 1 {
				t.Fatalf("got %d domains, err=%v", len(domains), err)
			}
		})
	}
}
