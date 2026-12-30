package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccGlueRecordResource(t *testing.T) {
	// Registries reject documentation ranges. Use public resolver addresses
	// for this temporary host without delegating the domain to it.
	const name = "porkbun_glue_record.test"
	importID := testAccDomain() + ":acctest-glue"
	config := func(ips string) string {
		return fmt.Sprintf(`
resource "porkbun_glue_record" "test" {
  domain    = %q
  subdomain = "acctest-glue"
  ips       = %s
}
`, testAccDomain(), ips)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config(`["1.1.1.1", "2606:4700:4700::1111"]`),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(name, tfjsonpath.New("domain"), knownvalue.StringExact(testAccDomain())),
					statecheck.ExpectKnownValue(name, tfjsonpath.New("subdomain"), knownvalue.StringExact("acctest-glue")),
					statecheck.ExpectKnownValue(name, tfjsonpath.New("ips"), knownvalue.SetExact([]knownvalue.Check{
						knownvalue.StringExact("1.1.1.1"), knownvalue.StringExact("2606:4700:4700::1111"),
					})),
				},
			},
			{
				ResourceName:    name,
				ImportState:     true,
				ImportStateId:   importID,
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
			{
				ResourceName:                         name,
				ImportState:                          true,
				ImportStateId:                        importID,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "subdomain",
			},
			{
				Config: config(`["1.0.0.1"]`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(name, plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(name, tfjsonpath.New("ips"), knownvalue.SetExact([]knownvalue.Check{
						knownvalue.StringExact("1.0.0.1"),
					})),
				},
			},
			{
				Config: `provider "porkbun" {}`,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(name, plancheck.ResourceActionDestroy),
					},
				},
			},
		},
	})
}
