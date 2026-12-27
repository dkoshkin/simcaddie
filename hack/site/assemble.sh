#!/usr/bin/env bash
# Copyright 2026 Dimitri Koshkin. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

# Puts the whole website in a folder: the page from main, and a preview of each open pull request that changes
# it, in preview/pr-<number>. GitHub Pages replaces everything each time, so they are always published together.
#
# The license texts are added from the top of the repo, because the footer links to them.
#
# Only pull requests from this repo get a preview, because it is shown on our own address. Nothing in them is run.
#
# Usage: hack/site/assemble.sh <new folder>. It needs gh, and GH_TOKEN in a workflow.

set -euo pipefail

out=$1
mkdir "${out}"

# copy_site <commit> <folder>
copy_site() {
  local files
  files=$(mktemp -d)
  git archive "$1" site/public LICENSE licenses | tar -x -C "${files}"
  if [[ -n "$(find "${files}" -type l)" ]]; then
    echo "$1 has symbolic links, so it is left out" >&2
    return
  fi
  mkdir -p "$2"
  cp -R "${files}/site/public/." "$2"
  cp "${files}/LICENSE" "$2/LICENSE.txt"
  cp -R "${files}/licenses" "$2"
}

git fetch --quiet origin main
if git cat-file -e origin/main:site/public/index.html 2>/dev/null; then
  copy_site origin/main "${out}"
fi

gh pr list --state open --limit 100 --json number,headRefOid,isCrossRepository,files --jq '
  .[] | select(.isCrossRepository | not)
  | select(any(.files[]; .path | startswith("site/public/")))
  | "\(.number) \(.headRefOid)"' |
  while read -r number commit; do
    git fetch --quiet origin "${commit}"
    # One without a page or licenses is left out, so that it cannot stop the others from being published.
    if git cat-file -e "${commit}:site/public/index.html" 2>/dev/null &&
      git cat-file -e "${commit}:LICENSE" 2>/dev/null &&
      git cat-file -e "${commit}:licenses" 2>/dev/null; then
      copy_site "${commit}" "${out}/preview/pr-${number}"
    fi
  done
