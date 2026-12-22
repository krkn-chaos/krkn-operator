#!/usr/bin/env bash

set -euo pipefail

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
fixture="$script_dir/testdata/releases.json"
ai_fixture="$script_dir/testdata/ai-releases.json"
selector="$script_dir/select-compatible-release.sh"

# Assertions must fail loudly and behave the same on every bash version:
# bare `[[ ... ]]` failures are silent, and bash 3.2 does not apply errexit
# after a command substitution whose function used `||` internally.
assert_select() {
  local description=$1 expected=$2
  shift 2
  local actual
  if ! actual=$(bash "$selector" "$@"); then
    echo "$description: selector failed" >&2
    exit 1
  fi
  if [[ "$expected" != "$actual" ]]; then
    echo "$description: expected '$expected', got '$actual'" >&2
    exit 1
  fi
}

assert_select "latest compatible beta" "v1.1.0-beta.3" example/component v1.1.0-beta.1 "$fixture"
assert_select "latest compatible rc" "v1.1.0-rc2" example/component v1.1.0-rc1 "$fixture"
assert_select "latest stable release" "v1.1.2" example/component v1.1.0 "$fixture"
assert_select "all compatible betas" $'v1.1.0-beta.3\nv1.1.0-beta.1' example/component v1.1.0-beta.1 "$fixture" --all
assert_select "all compatible rcs" $'v1.1.0-rc2\nv1.1.0-rc1' example/component v1.1.0-rc1 "$fixture" --all
assert_select "all stable releases" $'v1.1.2\nv1.1.0' example/component v1.1.0 "$fixture" --all
if bash "$selector" example/component v2.0.0 "$fixture" >/dev/null 2>&1; then
  echo "missing compatible release must fail" >&2
  exit 1
fi

assert_select "latest stable AI release" "0.2.0" krkn-chaos/krkn-ai latest-stable "$ai_fixture"
assert_select "all stable AI releases" $'0.2.0\nv0.1.10\nv0.1.9\nv0.1.2' krkn-chaos/krkn-ai latest-stable "$ai_fixture" --all
assert_select "stable AI release from inline releases" "v0.1.10" krkn-chaos/krkn-ai latest-stable \
  <(printf '%s\n' '[{"tag_name":"v0.1.9"},{"tag_name":"v0.1.10"}]')
if bash "$selector" krkn-chaos/krkn-ai latest-stable \
  <(printf '%s\n' '[{"tag_name":"v1.0.0-rc1","prerelease":true},{"tag_name":"v0.1.2","draft":true}]') \
  >/dev/null 2>&1; then
  echo "missing stable AI release must fail rather than selecting a draft or prerelease" >&2
  exit 1
fi

echo "compatible release selection tests passed"
