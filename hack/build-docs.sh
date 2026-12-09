#!/usr/bin/env bash
# Build the versioned docs site into site/public.
#
#   /            redirects to /latest/
#   /latest/     a symlink to the newest release; the Pages upload follows it
#   /develop/    the current checkout (main)
#   /<tag>/      each published release (no pre-releases) whose tree has a
#                site/, built from its own site/ and docs/
#   /<version>/  each version mike published to the gh-pages branch before the
#                move to Hugo, copied as it is
#
# These are the URLs mike used, so links into the old site keep working.
#
# The version dropdown is injected into every build as
# site/config/_default/menus.json, so even an old release lists the newest.
# Hugo replaces a menu from there rather than appending to the one in
# hugo.toml, so the file carries that tree's own menu entries too. The mike
# versions read their dropdown and the alias "latest" from /versions.json,
# which is written anew for the same reason.
#
# /develop/ and every release but the newest show a banner that links to
# /latest/.
#
# Only the current checkout fails on a Hugo warning. A released tree cannot be
# fixed anymore, and a newer Hugo deprecating something in it must not block
# every later deploy.
#
# Needs bash 4.4 or newer, git, gh (authenticated, GH_TOKEN in CI), jq, hugo
# and go.
set -euo pipefail

# Older bash, such as macOS's /bin/bash, treats an empty array as unset under
# `set -u`, and there are none until the first release with a site/.
if ((BASH_VERSINFO[0] < 4 || (BASH_VERSINFO[0] == 4 && BASH_VERSINFO[1] < 4))); then
  echo "error: needs bash 4.4 or newer (the dev shell has one), not $BASH_VERSION" >&2
  exit 1
fi

BASE_URL="${BASE_URL:-https://arc.opendefense.cloud}"
BASE_URL="${BASE_URL%/}"
# The branch mike published to. Missing locally unless fetched.
ARCHIVE_REF="${ARCHIVE_REF:-origin/gh-pages}"
out="$PWD/site/public"

# A checked assignment: a failed lookup must stop the build, not deploy a site
# without its versions. An empty list is fine. gh lists releases by creation
# date; they are sorted by version instead, so a backport published after a
# newer release does not become the latest.
releases="$(gh release list --exclude-drafts --exclude-pre-releases --limit 200 --json tagName -q '.[].tagName')"
tags=()
while read -r t; do
  [ -n "$t" ] || continue
  if git cat-file -e "$t:site/hugo.toml" 2> /dev/null; then tags+=("$t"); fi
done < <(sort -rV <<< "$releases")

# Without the archive a deploy would remove the old versions from the site, so
# CI fails; a local build only warns.
archived=()
if git rev-parse -q --verify "$ARCHIVE_REF" > /dev/null; then
  # A checked assignment, like the releases above.
  mike_versions="$(git show "$ARCHIVE_REF:versions.json" | jq -r '.[].version | select(. != "develop")')"
  while read -r v; do
    [ -n "$v" ] || continue
    [[ " ${tags[*]} " == *" $v "* ]] || archived+=("$v")
  done <<< "$mike_versions"
elif [ -n "${CI:-}" ]; then
  echo "error: $ARCHIVE_REF not found, the deploy would drop the mike versions" >&2
  exit 1
else
  echo "warning: $ARCHIVE_REF not found, building without the mike versions" >&2
fi
# Newest first: the mike versions are older than any release built with Hugo,
# and versions.json lists them newest first.
versions=("${tags[@]}" "${archived[@]}")

tmp="$(mktemp -d)"
cleanup() {
  for t in "${tags[@]}"; do git worktree remove --force "$tmp/$t" 2> /dev/null || true; done
  rm -rf "$tmp" site/config/_default/menus.json
}
trap cleanup EXIT

# menu <tree> <label>: the tree's own main menu plus the dropdown, labelled
# with the version being built.
menu() {
  local file="$1/site/config/_default/menus.json" json
  rm -f "$file"
  [ "${#versions[@]}" -gt 0 ] || return 0
  # Into a variable first: redirecting straight into $file would create it
  # empty before hugo config reads the config directory.
  json="$(hugo config --source "$1/site" --format json | jq --arg label "$2" --arg base "$BASE_URL" '
    (.menus.main // []) as $own
    | {main: ($own
        + [{identifier: "versions", name: $label, weight: (($own | map(.weight // 0) | max // 0) + 1)}]
        + [$ARGS.positional[] | {parent: "versions", name: ., url: "\($base)/\(.)/"}])}
  ' --args develop "${versions[@]}")"
  mkdir -p "$(dirname "$file")"
  printf '%s\n' "$json" > "$file"
}

# build <tree> <label> <git ref> [hugo flags...]: into /<label>/.
build() {
  local tree="$1" label="$2" ref="$3"
  shift 3
  menu "$tree" "$label"
  # ref: links to repository files point at the version being read.
  local env=(HUGO_PARAMS_REF="$ref") latest="[Go to the latest release]($BASE_URL/latest/)."
  if [ "${#versions[@]}" -gt 0 ] && [ "$label" != "${versions[0]}" ]; then
    env+=(HUGO_PARAMS_BANNER_KEY="outdated-$label")
    if [ "$label" = develop ]; then
      env+=(HUGO_PARAMS_BANNER_MESSAGE="These are the docs of the development version. $latest")
    else
      env+=(HUGO_PARAMS_BANNER_MESSAGE="These are the docs of $label, not the latest release. $latest")
    fi
  fi
  env "${env[@]}" hugo build --source "$tree/site" --minify \
    --baseURL "$BASE_URL/$label/" --destination "$out/$label" "$@"
}

rm -rf "$out"
build . develop main --panicOnWarning
for t in "${tags[@]}"; do
  git worktree add --quiet --detach "$tmp/$t" "$t"
  build "$tmp/$t" "$t" "$t"
done
# Pages answers a missing path with the 404.html at the root.
cp "$out/develop/404.html" "$out/404.html"

if [ "${#archived[@]}" -gt 0 ]; then
  git archive "$ARCHIVE_REF" "${archived[@]}" | tar -x -C "$out"
  jq -n '[$ARGS.positional | to_entries[]
    | {version: .value, title: .value, aliases: (if .key == 1 then ["latest"] else [] end)}]
  ' --args develop "${versions[@]}" > "$out/versions.json"
fi
# Without any release, the root leads to /develop/ instead.
root="$BASE_URL/develop/"
if [ "${#versions[@]}" -gt 0 ]; then
  ln -s "${versions[0]}" "$out/latest"
  root="$BASE_URL/latest/"
fi
cat > "$out/index.html" << EOF
<!doctype html>
<meta charset="utf-8">
<meta http-equiv="refresh" content="0; url=$root">
<link rel="canonical" href="$root">
<a href="$root">$root</a>
EOF
