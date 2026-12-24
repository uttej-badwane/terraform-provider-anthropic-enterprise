package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const storageAddr = "anthropic_external_storage.test"

func storageConfig(bucket, name, extra string) string {
	return providerConfig + fmt.Sprintf(`
resource "anthropic_external_storage" "test" {
  cloud        = "aws"
  bucket_name  = %q
  region       = "us-east-1"
  account_id   = "123456789012"
  display_name = %q
  %s
}
`, bucket, name, extra)
}

func TestAccExternalStorageResource(t *testing.T) {
	skipUnlessMock(t) // registering a bucket needs one set up in a cloud account
	bucket := acctest.RandomWithPrefix("tf-acc")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: storageConfig(bucket, "first", ""),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(storageAddr, tfjsonpath.New("status"), knownvalue.StringExact("available")),
					statecheck.ExpectKnownValue(storageAddr, tfjsonpath.New("healthy"), knownvalue.Bool(true)),
				},
			},
			{ResourceName: storageAddr, ImportState: true, ImportStateVerify: true},
			{
				Config: storageConfig(bucket, "second", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(storageAddr, plancheck.ResourceActionUpdate)},
				},
			},
			{
				Config: storageConfig(bucket, "second", "") + `
data "anthropic_external_storage" "one" { id = anthropic_external_storage.test.id }
data "anthropic_external_storages" "all" { depends_on = [anthropic_external_storage.test] }
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.anthropic_external_storage.one", tfjsonpath.New("display_name"), knownvalue.StringExact("second")),
					statecheck.ExpectKnownValue("data.anthropic_external_storages.all", tfjsonpath.New("storages"), knownvalue.ListSizeExact(1)),
				},
			},
		},
	})
}

// A bucket Anthropic cannot reach stays registered, and each apply retries
// the activation.
func TestAccExternalStorageResource_activationRetried(t *testing.T) {
	skipUnlessMock(t)
	bucket := "unreachable-" + acctest.RandString(8)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:             storageConfig(bucket, "x", ""),
				ExpectNonEmptyPlan: true, // the retry is planned on purpose
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(storageAddr, tfjsonpath.New("status"), knownvalue.StringExact("pending_configuration")),
				},
			},
			{
				Config:      storageConfig(bucket, "x", ""),
				ExpectError: regexp.MustCompile(`could\s+not\s+reach\s+the\s+bucket`),
			},
			// activate = false stops the retries.
			{Config: storageConfig(bucket, "x", "activate = false")},
			{
				Config:           storageConfig(bucket, "x", "activate = false"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
			},
		},
	})
}

func TestAccExternalStorageResource_awsNeedsAccount(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: providerConfig + `
resource "anthropic_external_storage" "bad" {
  cloud       = "aws"
  bucket_name = "example-bucket"
  region      = "us-east-1"
}
`,
			ExpectError: regexp.MustCompile(`account_id\s+is\s+required`),
		}},
	})
}
