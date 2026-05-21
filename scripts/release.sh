#!/usr/bin/env bash
# Release: pre-flight, smoke, wait for CI green, tag, GitHub release.
# Tag-based versioning — no version file to bump.
# Requires: gh CLI logged in, just.
# Usage: scripts/release.sh <version>   # v-prefixed semver, e.g. v0.1.1

set -euo pipefail
shopt -s inherit_errexit

# --- output helpers ---------------------------------------------------------

if [[ -t 1 ]] && [[ -z "${NO_COLOR:-}" ]]; then
  C_RESET=$'\e[0m'
  C_DIM=$'\e[2m'
  C_INFO=$'\e[36m'
  C_OK=$'\e[32m'
  C_FAIL=$'\e[31m'
else
  C_RESET="" C_DIM="" C_INFO="" C_OK="" C_FAIL=""
fi

info() { echo "${C_INFO}→${C_RESET} $*"; }
note() { echo "${C_DIM}  $*${C_RESET}"; }
ok()   { echo "${C_OK}✓${C_RESET} $*"; }
fail() { echo "${C_FAIL}✗${C_RESET} $*" >&2; exit 1; }

# --- low-level helpers ------------------------------------------------------

ci_run_id_for_head() {
  gh run list \
    --workflow ci.yml \
    --branch main \
    --commit "$(git rev-parse HEAD)" \
    --limit 1 \
    --json databaseId \
    --jq '.[0].databaseId'
}

# --- steps ------------------------------------------------------------------

parse_args() {
  [[ $# -eq 1 ]] || fail "usage: $0 <version>"
  tag=$1
  [[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] \
    || fail "version must be v-prefixed semver (e.g. v0.1.1)"
  readonly tag
}

check_tools() {
  command -v gh   >/dev/null || fail "install gh CLI"
  command -v just >/dev/null || fail "install just"
}

pre_flight() {
  info "pre-flight"
  [[ -z "$(git status --porcelain)" ]]                            || fail "working tree not clean"
  [[ "$(git branch --show-current)" == "main" ]]                  || fail "not on main"
  git fetch origin
  [[ "$(git rev-parse HEAD)" == "$(git rev-parse origin/main)" ]] || fail "local main differs from origin/main"
  ! git rev-parse "$tag" >/dev/null 2>&1                          || fail "tag $tag already exists"
}

smoke() {
  info "smoke: just check"
  just check
}

wait_for_ci() {
  local run_id
  info "waiting for CI on $(git rev-parse --short HEAD)"
  sleep 5
  run_id=$(ci_run_id_for_head)
  [[ -n "$run_id" ]] || fail "no ci.yml run found for current commit"
  gh run watch --exit-status "$run_id"
}

create_tag() {
  info "tagging $tag"
  git tag -a "$tag" -m "Release $tag"
  git push origin "$tag"
}

publish_release() {
  info "creating GitHub release"
  gh release create "$tag" --generate-notes
}

done_msg() {
  ok "release $tag published"
}

# --- main -------------------------------------------------------------------

main() {
  parse_args "$@"
  check_tools
  pre_flight
  smoke
  wait_for_ci
  create_tag
  publish_release
  done_msg
}

main "$@"
