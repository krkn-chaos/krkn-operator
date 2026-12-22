#!/usr/bin/env bash

set -euo pipefail

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
fixture="$script_dir/testdata/catalog-template-minors.yaml"

# shellcheck source=catalog-channel.sh
source "$script_dir/catalog-channel.sh"

# A release that opens a new minor channel chains to the head of the highest
# published earlier minor.
actual=$(previous_minor_channel_head "$fixture" krkn-operator stable-ocp 1.2.0)
[[ "$actual" == krkn-operator.v1.1.1 ]]

# The bare base channel is the 1.0 line and backs the 1.1.0 fallback.
actual=$(previous_minor_channel_head "$fixture" krkn-operator stable-ocp 1.1.0)
[[ "$actual" == krkn-operator.v1.0.10 ]]

# Channels without entries are skipped, so 1.3.0 falls back to the highest
# channel that has entries below it.
actual=$(previous_minor_channel_head "$fixture" krkn-operator stable-ocp 1.3.0)
[[ "$actual" == krkn-operator.v1.1.1 ]]

# Major releases fall back to the highest published earlier minor.
actual=$(previous_minor_channel_head "$fixture" krkn-operator stable-ocp 2.0.0)
[[ "$actual" == krkn-operator.v1.1.1 ]]

# Nothing exists below the first release line.
actual=$(previous_minor_channel_head "$fixture" krkn-operator stable-ocp 1.0.1)
[[ -z "$actual" ]]

# Channels from other packages and channels that do not follow the
# base-channel naming convention are ignored (the fixture carries both).
actual=$(previous_minor_channel_head "$fixture" other-operator stable-ocp 1.2.0)
[[ -z "$actual" ]]

# Invalid versions are rejected.
if previous_minor_channel_head "$fixture" krkn-operator stable-ocp not-a-version >/dev/null 2>&1; then
  echo "invalid release version was accepted" >&2
  exit 1
fi

# write_release_config keeps replaces optional.
config_dir=$(mktemp -d "${TMPDIR:-/tmp}/test-release-config.XXXXXX")
trap 'rm -rf "$config_dir"' EXIT
write_release_config "$config_dir" stable-ocp-1.2 ""
! grep -q '^    replaces:' "$config_dir/release-config.yaml"
write_release_config "$config_dir" stable-ocp-1.2 krkn-operator.v1.1.1
grep -Fxq '    replaces: krkn-operator.v1.1.1' "$config_dir/release-config.yaml"

echo "catalog channel helper tests passed"
