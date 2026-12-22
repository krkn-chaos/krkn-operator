#!/usr/bin/env bash

ensure_catalog_channel() {
  local catalog_template=$1
  local package_name=$2
  local channel_name=$3
  local channel_count

  export OLM_PACKAGE_NAME="$package_name" OLM_CHANNEL_NAME="$channel_name"
  channel_count=$(yq -r '[.entries[] | select(.schema == "olm.channel" and .package == strenv(OLM_PACKAGE_NAME) and .name == strenv(OLM_CHANNEL_NAME))] | length' "$catalog_template")
  if [[ "$channel_count" == 0 ]]; then
    yq -i '.entries += [{"entries": [], "name": strenv(OLM_CHANNEL_NAME), "package": strenv(OLM_PACKAGE_NAME), "schema": "olm.channel"}]' "$catalog_template"
  elif [[ "$channel_count" != 1 ]]; then
    echo "expected at most one $package_name/$channel_name channel entry, found $channel_count" >&2
    return 1
  fi
}

channel_has_entries() {
  local catalog_template=$1
  local package_name=$2
  local channel_name=$3
  export OLM_PACKAGE_NAME="$package_name" OLM_CHANNEL_NAME="$channel_name"
  [[ "$(yq -r '[.entries[] | select(.schema == "olm.channel" and .package == strenv(OLM_PACKAGE_NAME) and .name == strenv(OLM_CHANNEL_NAME) and (.entries | length > 0))] | length' "$catalog_template")" == 1 ]]
}

update_default_channel() {
  local catalog_template=$1
  local package_name=$2
  local channel_name=$3
  export OLM_PACKAGE_NAME="$package_name" OLM_CHANNEL_NAME="$channel_name"
  yq -i '(.entries[] | select(.schema == "olm.package" and .name == strenv(OLM_PACKAGE_NAME)) | .defaultChannel) = strenv(OLM_CHANNEL_NAME)' "$catalog_template"
}

write_release_config() {
  local version_dir=$1
  local channel_name=$2
  local previous_bundle=$3

  cat > "$version_dir/release-config.yaml" <<EOF
---
catalog_templates:
  - template_name: basic.yaml
    channels:
      - $channel_name
EOF
  if [[ -n "$previous_bundle" ]]; then
    printf '    replaces: %s\n' "$previous_bundle" >>"$version_dir/release-config.yaml"
  fi
}

# previous_minor_channel_head prints the channel head of the highest published
# minor channel below the given release version, or nothing when no earlier
# channel exists. The bare base channel counts as the 1.0 line because
# release_channel_for_version keeps 1.0.x there; suffixed channels compare by
# their major.minor. It supplies the replaces target when a release opens a
# new minor channel so the catalog upgrade graph stays connected across the
# channel switch.
previous_minor_channel_head() {
  local catalog_template=$1
  local package_name=$2
  local base_channel=$3
  local version=$4
  local script_dir major minor target_key
  local channel suffix key best_key=-1 best_channel=""

  [[ "$version" =~ ^([0-9]+)\.([0-9]+)\.[0-9]+([-.+][0-9A-Za-z.-]+)?$ ]] || return 2
  major=${BASH_REMATCH[1]}
  minor=${BASH_REMATCH[2]}
  target_key=$(( major * 1000 + minor ))

  export OLM_PACKAGE_NAME="$package_name"
  while IFS= read -r channel; do
    [[ -n "$channel" ]] || continue
    if [[ "$channel" == "$base_channel" ]]; then
      key=1000
    elif [[ "$channel" == "$base_channel-"* ]]; then
      suffix=${channel#"$base_channel"-}
      [[ "$suffix" =~ ^([0-9]+)\.([0-9]+)$ ]] || continue
      key=$(( ${BASH_REMATCH[1]} * 1000 + ${BASH_REMATCH[2]} ))
    else
      continue
    fi
    (( key < target_key && key > best_key )) || continue
    best_key=$key
    best_channel=$channel
  done < <(yq -r \
    '.entries[]
     | select(.schema == "olm.channel" and .package == strenv(OLM_PACKAGE_NAME) and (.entries | length > 0))
     | .name' \
    "$catalog_template")

  [[ -n "$best_channel" ]] || return 0
  script_dir=$(CDPATH= cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
  bash "$script_dir/channel-head.sh" "$catalog_template" "$package_name" "$best_channel"
}
