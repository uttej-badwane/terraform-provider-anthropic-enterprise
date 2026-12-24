package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/uttej-badwane/terraform-provider-anthropic-enterprise/internal/mock"
)

func claudeTagConfig(bundleID, channelSettings, extra string) string {
	return providerConfig + fmt.Sprintf(`
resource "anthropic_claude_tag_slack_workspace" "test" {
  slack_workspace_id = %[1]q
  guest_policy       = "restrict"
  model              = "claude-opus-5-6"
}

resource "anthropic_claude_tag_slack_channel" "test" {
  slack_workspace_id = %[1]q
  slack_channel_id   = "C0123ABCD"
  %[3]s
}

resource "anthropic_claude_tag_bundle_target" "channel" {
  bundle_id  = %[2]q
  channel_id = anthropic_claude_tag_slack_channel.test.id
}

resource "anthropic_claude_tag_bundle_target" "workspace" {
  bundle_id    = %[2]q
  workspace_id = anthropic_claude_tag_slack_workspace.test.id
}
%[4]s
`, mock.MockSlackWorkspace, bundleID, channelSettings, extra)
}

// Claude Tag changes what Claude does in a real Slack workspace, so the suite
// runs it on the mock only.
func TestAccClaudeTagResources(t *testing.T) {
	skipUnlessMock(t)
	_, bundle := testMock.ClaudeTagIDs()
	const chAddr = "anthropic_claude_tag_slack_channel.test"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: claudeTagConfig(bundle, `instructions = "Answer in the thread."
  reply_mode   = "mention_only"`, ""),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("anthropic_claude_tag_slack_workspace.test", tfjsonpath.New("id"), knownvalue.StringRegexp(regexp.MustCompile(`^slws_`))),
					statecheck.ExpectKnownValue(chAddr, tfjsonpath.New("id"), knownvalue.StringRegexp(regexp.MustCompile(`^slch_`))),
					statecheck.ExpectKnownValue(chAddr, tfjsonpath.New("reply_mode"), knownvalue.StringExact("mention_only")),
					statecheck.ExpectKnownValue(chAddr, tfjsonpath.New("enabled"), knownvalue.Null()),
				},
			},
			// Dropping a setting clears it; reply_mode, which cannot be cleared, stays.
			{
				Config: claudeTagConfig(bundle, `enabled = false`, ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(chAddr, plancheck.ResourceActionUpdate),
				}},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(chAddr, tfjsonpath.New("instructions"), knownvalue.Null()),
					statecheck.ExpectKnownValue(chAddr, tfjsonpath.New("enabled"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue(chAddr, tfjsonpath.New("reply_mode"), knownvalue.StringExact("mention_only")),
				},
			},
			{
				ResourceName:                         "anthropic_claude_tag_slack_workspace.test",
				ImportState:                          true,
				ImportStateId:                        mock.MockSlackWorkspace,
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "slack_workspace_id",
			},
			{ResourceName: chAddr, ImportState: true, ImportStateVerify: true},
			{
				ResourceName:      "anthropic_claude_tag_bundle_target.channel",
				ImportState:       true,
				ImportStateIdFunc: compositeImportID("anthropic_claude_tag_bundle_target.channel", "bundle_id", "id"),
				ImportStateVerify: true,
			},
			{
				Config: claudeTagConfig(bundle, `enabled = false`, fmt.Sprintf(`
data "anthropic_claude_tag_slack_workspaces" "all" { depends_on = [anthropic_claude_tag_slack_workspace.test] }
data "anthropic_claude_tag_slack_channels" "all" {
  slack_workspace_id = %q
  depends_on         = [anthropic_claude_tag_slack_channel.test]
}
data "anthropic_claude_tag_bundles" "all" {}
`, mock.MockSlackWorkspace)),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.anthropic_claude_tag_slack_workspaces.all", tfjsonpath.New("workspaces").AtSliceIndex(0).AtMapKey("settings").AtMapKey("guest_policy"), knownvalue.StringExact("restrict")),
					statecheck.ExpectKnownValue("data.anthropic_claude_tag_slack_channels.all", tfjsonpath.New("channels"), knownvalue.ListSizeExact(1)),
					statecheck.ExpectKnownValue("data.anthropic_claude_tag_bundles.all", tfjsonpath.New("bundles"), knownvalue.ListSizeExact(1)),
				},
			},
			// remove_on_destroy turns Claude off before removing, which the API requires.
			{Config: claudeTagConfig(bundle, `remove_on_destroy = true`, "")},
		},
	})
}

func TestAccClaudeTagBundleTarget_oneTarget(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: providerConfig + `
resource "anthropic_claude_tag_bundle_target" "bad" { bundle_id = "capp_01Example0000000000000000" }
`,
			ExpectError: regexp.MustCompile(`Set\s+exactly\s+one\s+of\s+channel_id\s+and\s+workspace_id`),
		}},
	})
}

func TestAccClaudeTagSlackWorkspace_notConnected(t *testing.T) {
	skipUnlessMock(t)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: providerConfig + `
resource "anthropic_claude_tag_slack_workspace" "bad" { slack_workspace_id = "T9999ZZZZ" }
`,
			ExpectError: regexp.MustCompile(`is\s+not\s+connected\s+to\s+Claude\s+Tag`),
		}},
	})
}
