package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccDomainNameserversResource_GenerateConfig(t *testing.T) {
	// Plan the import of the current delegation without ever applying nameserver changes.
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:          `provider "porkbun" {}`,
				ResourceName:    "porkbun_nameservers.test",
				ImportState:     true,
				ImportStateId:   testAccDomain(),
				ImportStateKind: resource.ImportBlockWithID,
				GenerateConfig:  true,
			},
		},
	})
}
