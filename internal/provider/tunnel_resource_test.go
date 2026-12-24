package provider

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

// A placeholder CA certificate. Only its shape matters to the mock.
const testCAPEM = `-----BEGIN CERTIFICATE-----
MIIBExampleExampleExampleExampleExampleExampleExampleExample
-----END CERTIFICATE-----
`

const tunnelConfig = `
resource "anthropic_tunnel" "test" { display_name = "tf-acc-tunnel" }

resource "anthropic_tunnel_certificate" "test" {
  tunnel_id          = anthropic_tunnel.test.id
  ca_certificate_pem = <<-EOT
` + testCAPEM + `EOT
}
`

// Tunnels archive irreversibly, so the suite only runs them on the mock.
func TestAccTunnelResource(t *testing.T) {
	skipUnlessMock(t)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + tunnelConfig,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("anthropic_tunnel.test", tfjsonpath.New("domain"), knownvalue.StringRegexp(regexp.MustCompile(`\.tunnel\.example\.com$`))),
					statecheck.ExpectKnownValue("anthropic_tunnel_certificate.test", tfjsonpath.New("fingerprint"), knownvalue.NotNull()),
				},
			},
			{ResourceName: "anthropic_tunnel.test", ImportState: true, ImportStateVerify: true},
			{
				Config: providerConfig + tunnelConfig + `
data "anthropic_tunnels" "all" { depends_on = [anthropic_tunnel.test] }
data "anthropic_tunnel" "one" { id = anthropic_tunnel.test.id }
data "anthropic_tunnel_certificates" "certs" {
  tunnel_id  = anthropic_tunnel.test.id
  depends_on = [anthropic_tunnel_certificate.test]
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.anthropic_tunnels.all", tfjsonpath.New("tunnels"), knownvalue.ListSizeExact(1)),
					statecheck.ExpectKnownValue("data.anthropic_tunnel.one", tfjsonpath.New("display_name"), knownvalue.StringExact("tf-acc-tunnel")),
					statecheck.ExpectKnownValue("data.anthropic_tunnel_certificates.certs", tfjsonpath.New("certificates"), knownvalue.ListSizeExact(1)),
				},
			},
			// A new name replaces the tunnel, and with it the certificate.
			{
				Config: providerConfig + regexp.MustCompile(`tf-acc-tunnel`).ReplaceAllString(tunnelConfig, "tf-acc-tunnel-2"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("anthropic_tunnel.test", plancheck.ResourceActionDestroyBeforeCreate),
					plancheck.ExpectResourceAction("anthropic_tunnel_certificate.test", plancheck.ResourceActionDestroyBeforeCreate),
				}},
			},
		},
	})
}

// The PEM is not returned, so an imported certificate takes the configured
// one in place instead of being replaced.
func TestAccTunnelCertificateResource_import(t *testing.T) {
	skipUnlessMock(t)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: providerConfig + tunnelConfig},
			{
				ResourceName:            "anthropic_tunnel_certificate.test",
				ImportState:             true,
				ImportStateIdFunc:       compositeImportID("anthropic_tunnel_certificate.test", "tunnel_id", "id"),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"ca_certificate_pem"},
			},
		},
	})
}

func TestAccTunnelTokenEphemeral(t *testing.T) {
	skipUnlessMock(t)
	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_10_0)},
		ProtoV6ProviderFactories: withEcho(),
		Steps: []resource.TestStep{{
			Config: providerConfig + `
resource "anthropic_tunnel" "test" {}

ephemeral "anthropic_tunnel_token" "test" { tunnel_id = anthropic_tunnel.test.id }

provider "echo" {
  data = { revealed = startswith(ephemeral.anthropic_tunnel_token.test.token, "tunnel_secret_") }
}

resource "echo" "test" {}
`,
			ExpectNonEmptyPlan: planIncludesEphemeralOpen(t),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("echo.test", tfjsonpath.New("data").AtMapKey("revealed"), knownvalue.Bool(true)),
			},
		}},
	})
}

func TestAccTunnelCertificateResource_notPEM(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: providerConfig + `
resource "anthropic_tunnel_certificate" "bad" {
  tunnel_id          = "tnl_01ExampleTunnel00000000000"
  ca_certificate_pem = "not a certificate"
}
`,
			ExpectError: regexp.MustCompile(`must\s+be\s+one\s+PEM\s+certificate`),
		}},
	})
}
