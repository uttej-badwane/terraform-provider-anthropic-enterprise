package provider

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func writePluginDir(t *testing.T, root, command string) string {
	t.Helper()
	dir := filepath.Join(root, "example-plugin")
	for _, d := range []string{".claude-plugin", "commands", ".git"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		".claude-plugin/plugin.json": `{"name":"example-plugin","displayName":"Example","description":"Formats release notes.","version":"1.0.0"}`,
		"commands/notes.md":          command,
		".git/HEAD":                  "ref: refs/heads/main\n", // skipped
	}
	for p, body := range files {
		if err := os.WriteFile(filepath.Join(dir, p), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func pluginConfig(dir, preference string) string {
	return providerConfig + fmt.Sprintf(`
resource "anthropic_plugin" "test" {
  source_dir    = %q
  release_notes = "First release."
}

resource "anthropic_rbac_group" "eng" { name = "tf-acc-plugin-eng" }

resource "anthropic_plugin_installation_setting" "org" {
  plugin_id               = anthropic_plugin.test.id
  target                  = "organization"
  installation_preference = %q
}

resource "anthropic_plugin_installation_setting" "eng" {
  plugin_id               = anthropic_plugin.test.id
  target                  = anthropic_rbac_group.eng.id
  installation_preference = "required"
}
`, dir, preference)
}

// Plugins are deleted on destroy and reach every member, so they run on the
// mock only.
func TestAccPluginResource(t *testing.T) {
	skipUnlessMock(t)
	root := t.TempDir()
	dir := writePluginDir(t, root, "Write release notes.\n")
	var first string
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: pluginConfig(dir, "available"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("anthropic_plugin.test", tfjsonpath.New("name"), knownvalue.StringExact("example-plugin")),
					statecheck.ExpectKnownValue("anthropic_plugin.test", tfjsonpath.New("display_name"), knownvalue.StringExact("Example")),
					statecheck.ExpectKnownValue("anthropic_plugin.test", tfjsonpath.New("marketplace_id"), knownvalue.StringRegexp(regexp.MustCompile(`^marketplace_`))),
				},
				Check: resource.TestCheckResourceAttrWith("anthropic_plugin.test", "served_version_id", func(v string) error {
					first = v
					return nil
				}),
			},
			{Config: pluginConfig(dir, "available"), PlanOnly: true},
			// Changing only the notes uploads nothing.
			{
				Config: regexp.MustCompile(`First release\.`).ReplaceAllString(pluginConfig(dir, "available"), "Notes edited."),
				Check: resource.TestCheckResourceAttrWith("anthropic_plugin.test", "served_version_id", func(v string) error {
					if v != first {
						return fmt.Errorf("served version moved from %s to %s", first, v)
					}
					return nil
				}),
			},
			// A file change uploads a version, which becomes the served one.
			{
				PreConfig: func() { writePluginDir(t, root, "Write release notes, grouped by area.\n") },
				Config:    pluginConfig(dir, "auto_install"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("anthropic_plugin.test", plancheck.ResourceActionUpdate),
					plancheck.ExpectResourceAction("anthropic_plugin_installation_setting.org", plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrWith("anthropic_plugin.test", "served_version_id", func(v string) error {
						if v == first {
							return fmt.Errorf("served version did not move from %s", v)
						}
						return nil
					}),
					func(s *terraform.State) error {
						rs := s.RootModule().Resources["anthropic_plugin.test"].Primary
						if got := testMock.PluginServedVersion(rs.ID); got != rs.Attributes["served_version_id"] {
							return fmt.Errorf("mock serves %s, state says %s", got, rs.Attributes["served_version_id"])
						}
						return nil
					},
				),
			},
			{
				ResourceName:            "anthropic_plugin.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"source_dir", "content_hash", "release_notes"},
			},
			{
				ResourceName:      "anthropic_plugin_installation_setting.eng",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: pluginConfig(dir, "auto_install") + `
data "anthropic_plugin" "one" { id = anthropic_plugin.test.id }
data "anthropic_plugins" "all" { depends_on = [anthropic_plugin_installation_setting.org] }
data "anthropic_plugin_marketplaces" "all" { depends_on = [anthropic_plugin.test] }
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.anthropic_plugin.one", tfjsonpath.New("organization_installation_preference"), knownvalue.StringExact("auto_install")),
					statecheck.ExpectKnownValue("data.anthropic_plugin.one", tfjsonpath.New("organization_installation_preference_inherited"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue("data.anthropic_plugins.all", tfjsonpath.New("plugins"), knownvalue.ListSizeExact(1)),
					statecheck.ExpectKnownValue("data.anthropic_plugin_marketplaces.all", tfjsonpath.New("marketplaces"), knownvalue.ListSizeExact(2)),
				},
			},
		},
	})
}

func TestAccPluginMarketplaceSettingsResource(t *testing.T) {
	skipUnlessMock(t)
	id := testMock.PluginMarketplaceID()
	cfg := func(pref string) string {
		return providerConfig + fmt.Sprintf(`
resource "anthropic_plugin_marketplace_settings" "test" {
  marketplace_id                  = %q
  default_installation_preference = %q
}
`, id, pref)
	}
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: cfg("available")},
			{Config: cfg("not_available")},
			{
				ResourceName:                         "anthropic_plugin_marketplace_settings.test",
				ImportState:                          true,
				ImportStateId:                        id,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "marketplace_id",
			},
		},
	})
}

func TestAccPluginResource_noManifest(t *testing.T) {
	dir := t.TempDir()
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      providerConfig + fmt.Sprintf(`resource "anthropic_plugin" "bad" { source_dir = %q }`, dir),
			ExpectError: regexp.MustCompile(`must\s+contain\s+\.claude-plugin/plugin\.json`),
		}},
	})
}
