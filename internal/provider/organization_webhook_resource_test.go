package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const webhookAddr = "anthropic_organization_webhook.test"

func webhookConfig(name, extra string, events ...string) string {
	list := ""
	for _, e := range events {
		list += fmt.Sprintf("%q, ", e)
	}
	return providerConfig + fmt.Sprintf(`
resource "anthropic_organization_webhook" "test" {
  url            = "https://example.com/anthropic-webhooks"
  name           = %q
  enabled_events = [%s]
  %s
}
`, name, list, extra)
}

// captureAttr stores an attribute's value so a later step can compare it.
func captureAttr(addr, key string, into *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(addr, key, func(v string) error {
		*into = v
		return nil
	})
}

func TestAccOrganizationWebhookResource(t *testing.T) {
	name := acctest.RandomWithPrefix("tf-acc")
	var id string
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: webhookConfig(name, "", "external_key.failed"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(webhookAddr, tfjsonpath.New("enabled"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue(webhookAddr, tfjsonpath.New("description"), knownvalue.StringExact("")),
					statecheck.ExpectKnownValue(webhookAddr, tfjsonpath.New("disabled_reason"), knownvalue.StringExact("")),
					statecheck.ExpectKnownValue(webhookAddr, tfjsonpath.New("enabled_events"),
						knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("external_key.failed")})),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					captureAttr(webhookAddr, "id", &id),
					// The create response carries the signing secret. It must
					// never reach state.
					resource.TestCheckNoResourceAttr(webhookAddr, "signing_secret"),
				),
			},
			{
				ResourceName:      webhookAddr,
				ImportState:       true,
				ImportStateVerify: true,
			},
			// Renaming, changing events and disabling all update in place.
			{
				Config: webhookConfig(name+"-renamed", "enabled = false", "external_key.failed", "external_storage.failed"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(webhookAddr, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(webhookAddr, tfjsonpath.New("name"), knownvalue.StringExact(name+"-renamed")),
					statecheck.ExpectKnownValue(webhookAddr, tfjsonpath.New("enabled"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue(webhookAddr, tfjsonpath.New("enabled_events"), knownvalue.SetSizeExact(2)),
				},
				Check: resource.TestCheckResourceAttrPtr(webhookAddr, "id", &id),
			},
			{
				Config: webhookConfig(name+"-renamed", "enabled = false", "external_key.failed", "external_storage.failed") + `
data "anthropic_organization_webhook" "one" { id = anthropic_organization_webhook.test.id }
data "anthropic_organization_webhooks" "all" { depends_on = [anthropic_organization_webhook.test] }
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.anthropic_organization_webhook.one", tfjsonpath.New("name"), knownvalue.StringExact(name+"-renamed")),
					statecheck.ExpectKnownValue("data.anthropic_organization_webhook.one", tfjsonpath.New("enabled"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue("data.anthropic_organization_webhooks.all", tfjsonpath.New("webhooks"), knownvalue.ListSizeExact(1)),
				},
			},
		},
	})
}

// Anthropic disables an endpoint whose deliveries keep failing. With enabled
// unset Terraform must accept that; with enabled = true it turns it back on.
func TestAccOrganizationWebhookResource_autoDisabled(t *testing.T) {
	skipUnlessMock(t)
	name := acctest.RandomWithPrefix("tf-acc")
	disable := func(s *terraform.State) error {
		id := s.RootModule().Resources[webhookAddr].Primary.ID
		if !testMock.AutoDisableWebhook(id, "too many failed deliveries") {
			return fmt.Errorf("webhook %s not found in the mock", id)
		}
		return nil
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: webhookConfig(name, "", "external_key.failed"),
				Check:  disable,
			},
			{
				Config: webhookConfig(name, "", "external_key.failed"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(webhookAddr, tfjsonpath.New("enabled"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue(webhookAddr, tfjsonpath.New("disabled_reason"), knownvalue.StringExact("too many failed deliveries")),
				},
			},
			{
				Config: webhookConfig(name, "enabled = true", "external_key.failed"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(webhookAddr, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(webhookAddr, tfjsonpath.New("enabled"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue(webhookAddr, tfjsonpath.New("disabled_reason"), knownvalue.StringExact("")),
				},
			},
		},
	})
}

// Creating with enabled = false needs a second call; the endpoint must end up
// disabled, not left enabled with a perpetual diff.
func TestAccOrganizationWebhookResource_createDisabled(t *testing.T) {
	name := acctest.RandomWithPrefix("tf-acc")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: webhookConfig(name, "enabled = false", "external_key.failed"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(webhookAddr, tfjsonpath.New("enabled"), knownvalue.Bool(false)),
			},
		}},
	})
}

func TestAccHTTPSRequired_organizationWebhookURL(t *testing.T) {
	skipUnlessMock(t)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: providerConfig + `
resource "anthropic_organization_webhook" "test" {
  url            = "http://example.com/anthropic-webhooks"
  enabled_events = ["external_key.failed"]
}
`,
			ExpectError: httpsRequired,
		}},
	})
}
