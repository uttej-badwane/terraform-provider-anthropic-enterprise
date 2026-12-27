#!/usr/bin/env bash
# Prints one JSON snapshot of the provider's public usage numbers: registry
# downloads in total and per version, GitHub release downloads per platform,
# and the repository's stars, forks and watchers.
#
# None of these name a user. The registry publishes only counts, and so does
# GitHub. The point is a dated history, so a change such as a new version
# taking over the downloads, or a second steady stream, can be seen. Named
# users come from ADOPTERS.md.
#
# Needs curl, jq and gh. gh must be signed in, or have GH_TOKEN set; the
# workflow passes the job's read token.
#
#   scripts/usage-snapshot.sh > snapshot.json
set -euo pipefail

repo="${GITHUB_REPOSITORY:-uttej-badwane/terraform-provider-anthropic-enterprise}"
provider="uttej-badwane/anthropic-enterprise"
registry="https://registry.terraform.io"

fetch() { curl -fsS --retry 3 --retry-delay 5 --max-time 30 "$1"; }

provider_json="$(fetch "${registry}/v2/providers/${provider}?include=provider-versions")"
provider_id="$(jq -r '.data.id' <<<"$provider_json")"
summary="$(fetch "${registry}/v2/providers/${provider_id}/downloads/summary" | jq '.data.attributes')"
versions="$(jq '[.included[]
  | select(.type == "provider-versions")
  | {version: .attributes.version, downloads: .attributes.downloads, published_at: .attributes["published-at"]}]
  | sort_by(.published_at) | reverse' <<<"$provider_json")"

# Release archives are named <project>_<version>_<os>_<arch>.zip. Checksums,
# signatures and the registry manifest are not installs, so they are left out.
releases="$(gh api --paginate "repos/${repo}/releases?per_page=100" --jq '.[] | {
    tag: .tag_name,
    platforms: ([.assets[]
      | select(.name | endswith(".zip"))
      | {key: (.name | capture("_(?<p>[a-z0-9]+_[a-z0-9]+)\\.zip$").p), value: .download_count}]
      | from_entries)
  }' | jq -s '.')"

repo_stats="$(gh api "repos/${repo}" --jq '{stars: .stargazers_count, forks: .forks_count, watchers: .subscribers_count}')"

jq -n \
  --arg taken_at "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  --argjson registry "$summary" \
  --argjson versions "$versions" \
  --argjson releases "$releases" \
  --argjson repo "$repo_stats" \
  '{taken_at: $taken_at, registry: ($registry + {versions: $versions}), github_releases: $releases, repository: $repo}'
