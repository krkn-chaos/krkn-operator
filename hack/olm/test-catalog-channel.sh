#!/usr/bin/env bash

set -euo pipefail

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
fixture="$script_dir/testdata/catalog-template-minors.yaml"

# shellcheck source=catalog-channel.sh
source "$script_dir/catalog-channel.sh"

# Assertions must fail loudly and behave the same on every bash version:
# bare `[[ ... ]]` failures are silent, and bash 3.2 does not apply errexit
# after a command substitution whose function used `||` internally.
assert_equals() {
  local description=$1 expected=$2 actual=$3
  if [[ "$expected" != "$actual" ]]; then
    echo "$description: expected '$expected', got '$actual'" >&2
    exit 1
  fi
}

assert_empty() {
  local description=$1 actual=$2
  if [[ -n "$actual" ]]; then
    echo "$description: expected no result, got '$actual'" >&2
    exit 1
  fi
}

# A release that opens a new minor channel chains to the head of the highest
# published earlier minor.
assert_equals "new minor channel chains to the previous minor head" \
  "krkn-operator.v1.1.1" \
  "$(previous_minor_channel_head "$fixture" krkn-operator stable-ocp 1.2.0)"

# The bare base channel is the 1.0 line and backs the 1.1.0 fallback.
assert_equals "bare base channel backs the 1.1.0 fallback" \
  "krkn-operator.v1.0.10" \
  "$(previous_minor_channel_head "$fixture" krkn-operator stable-ocp 1.1.0)"

# Channels without entries are skipped, so 1.3.0 falls back to the highest
# channel that has entries below it.
assert_equals "empty channels are skipped in the fallback" \
  "krkn-operator.v1.1.1" \
  "$(previous_minor_channel_head "$fixture" krkn-operator stable-ocp 1.3.0)"

# Major releases fall back to the highest published earlier minor.
assert_equals "major releases fall back to the highest earlier minor" \
  "krkn-operator.v1.1.1" \
  "$(previous_minor_channel_head "$fixture" krkn-operator stable-ocp 2.0.0)"

# Nothing exists below the first release line.
assert_empty "nothing exists below the first release line" \
  "$(previous_minor_channel_head "$fixture" krkn-operator stable-ocp 1.0.1)"

# The package filter scopes the lookup: other-operator resolves against its
# own channels, and a package without channels resolves to nothing.
assert_equals "package filter scopes the lookup" \
  "other-operator.v9.9.9" \
  "$(previous_minor_channel_head "$fixture" other-operator stable-ocp 1.2.0)"
assert_empty "package without channels resolves to nothing" \
  "$(previous_minor_channel_head "$fixture" absent-operator stable-ocp 1.2.0)"

# Invalid versions are rejected.
if previous_minor_channel_head "$fixture" krkn-operator stable-ocp not-a-version >/dev/null 2>&1; then
  echo "invalid release version was accepted" >&2
  exit 1
fi

# write_release_config keeps replaces optional.
config_dir=$(mktemp -d "${TMPDIR:-/tmp}/test-release-config.XXXXXX")
trap 'rm -rf "$config_dir"' EXIT
write_release_config "$config_dir" stable-ocp-1.2 ""
if grep -q '^    replaces:' "$config_dir/release-config.yaml"; then
  echo "empty previous bundle must not write replaces" >&2
  exit 1
fi
write_release_config "$config_dir" stable-ocp-1.2 krkn-operator.v1.1.1
grep -Fxq '    replaces: krkn-operator.v1.1.1' "$config_dir/release-config.yaml" || {
  echo "replaces line missing from release config" >&2
  exit 1
}

echo "catalog channel helper tests passed"
