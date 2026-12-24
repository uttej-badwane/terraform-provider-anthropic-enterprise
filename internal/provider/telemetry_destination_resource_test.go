package provider

import (
	"fmt"
	"maps"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const telemetryAddr = "anthropic_telemetry_destination.test"

func telemetryConfig(name, endpoint, headers, version, extra string) string {
	return providerConfig + fmt.Sprintf(`
resource "anthropic_workspace" "a" { name = "%[1]s-a" }

resource "anthropic_telemetry_destination" "test" {
  display_name    = %[1]q
  endpoint_url    = %[2]q
  headers         = %[3]s
  headers_version = %[4]q
  workspaces_type = "include"
  workspace_ids   = [anthropic_workspace.a.id]
  %[5]s
}
`, name, endpoint, headers, version, extra)
}

// expectMockHeaders checks the header values the mock holds, which no read
// returns.
func expectMockHeaders(want map[string]string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if testMock == nil {
			return nil
		}
		got := testMock.TelemetryHeaders(s.RootModule().Resources[telemetryAddr].Primary.ID)
		if !maps.Equal(got, want) {
			return fmt.Errorf("headers held by the API = %v, want %v", got, want)
		}
		return nil
	}
}

func TestAccTelemetryDestinationResource(t *testing.T) {
	name := acctest.RandomWithPrefix("tf-acc")
	two := `{ authorization = "Bearer one", "x-tenant" = "acme" }`
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: telemetryConfig(name, "https://otel.example.com", two, "1", ""),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(telemetryAddr, tfjsonpath.New("header_names"), knownvalue.SetSizeExact(2)),
					statecheck.ExpectKnownValue(telemetryAddr, tfjsonpath.New("headers"), knownvalue.Null()),
					statecheck.ExpectKnownValue(telemetryAddr, tfjsonpath.New("workspace_ids"), knownvalue.SetSizeExact(1)),
					statecheck.ExpectKnownValue(telemetryAddr, tfjsonpath.New("content_mode"), knownvalue.StringExact("metadata_only")),
					statecheck.ExpectKnownValue(telemetryAddr, tfjsonpath.New("enabled"), knownvalue.Bool(true)),
				},
				Check: expectMockHeaders(map[string]string{"authorization": "Bearer one", "x-tenant": "acme"}),
			},
			{
				ResourceName:            telemetryAddr,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"headers_version"},
			},
			// A new headers_version re-sends headers and removes those left out.
			{
				Config: telemetryConfig(name, "https://otel.example.com", `{ authorization = "Bearer two" }`, "2",
					`content_mode = "content"
  max_content_bytes = 4096`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(telemetryAddr, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(telemetryAddr, tfjsonpath.New("header_names"), knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("authorization")})),
					statecheck.ExpectKnownValue(telemetryAddr, tfjsonpath.New("max_content_bytes"), knownvalue.Int64Exact(4096)),
				},
				Check: expectMockHeaders(map[string]string{"authorization": "Bearer two"}),
			},
			// A new host makes the API drop headers; the provider sends them again
			// without a version change.
			{
				Config: telemetryConfig(name, "https://collector.example.com/otlp", `{ authorization = "Bearer two" }`, "2", ""),
				Check:  expectMockHeaders(map[string]string{"authorization": "Bearer two"}),
			},
			{
				Config: telemetryConfig(name, "https://collector.example.com/otlp", `{ authorization = "Bearer two" }`, "2", "") + `
data "anthropic_telemetry_destination" "one" { id = anthropic_telemetry_destination.test.id }
data "anthropic_telemetry_destinations" "all" { depends_on = [anthropic_telemetry_destination.test] }
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.anthropic_telemetry_destination.one", tfjsonpath.New("endpoint_url"), knownvalue.StringExact("https://collector.example.com/otlp")),
					statecheck.ExpectKnownValue("data.anthropic_telemetry_destinations.all", tfjsonpath.New("destinations"), knownvalue.ListSizeExact(1)),
				},
			},
		},
	})
}

// The API disables a destination after sustained failures. Unset enabled
// accepts that; enabled = true turns it back on.
func TestAccTelemetryDestinationResource_autoDisabled(t *testing.T) {
	skipUnlessMock(t)
	name := acctest.RandomWithPrefix("tf-acc")
	cfg := func(extra string) string {
		return telemetryConfig(name, "https://otel.example.com", `{ authorization = "x" }`, "1", extra)
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg(""),
				Check: func(s *terraform.State) error {
					if !testMock.AutoDisableTelemetry(s.RootModule().Resources[telemetryAddr].Primary.ID, "sustained_failure") {
						return fmt.Errorf("destination not found in the mock")
					}
					return nil
				},
			},
			{
				Config:           cfg(""),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()}},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(telemetryAddr, tfjsonpath.New("disabled_reason"), knownvalue.StringExact("sustained_failure")),
				},
			},
			{
				Config: cfg("enabled = true"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(telemetryAddr, tfjsonpath.New("enabled"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue(telemetryAddr, tfjsonpath.New("disabled_reason"), knownvalue.StringExact("")),
				},
			},
		},
	})
}

func TestAccTelemetryDestinationResource_allWithWorkspaceIDs(t *testing.T) {
	skipUnlessMock(t)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: providerConfig + `
resource "anthropic_telemetry_destination" "bad" {
  endpoint_url  = "https://otel.example.com"
  workspace_ids = ["wrkspc_01ExampleWorkspace000000"]
}
`,
			ExpectError: regexp.MustCompile(`workspace_ids\s+is\s+only\s+allowed`),
		}},
	})
}

func TestAccHTTPSRequired_telemetryEndpoint(t *testing.T) {
	skipUnlessMock(t)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: providerConfig + `
resource "anthropic_telemetry_destination" "bad" { endpoint_url = "http://otel.example.com" }
`,
			ExpectError: httpsRequired,
		}},
	})
}
