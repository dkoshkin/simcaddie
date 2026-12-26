#!/usr/bin/env bash
# Copyright 2026 Dimitri Koshkin. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

# Comments on each pull request that has a preview, with its address, unless it has that comment already. It looks at
# all of them, because a run that was replaced by a newer one did not get to comment.
#
# Usage: hack/site/comment.sh <folder made by assemble.sh> <address of the site>

set -euo pipefail

mark="<!-- website preview -->"

for folder in "$1"/preview/pr-*; do
  [[ -d ${folder} ]] || continue
  number=${folder##*/pr-}
  marks=$(gh api --paginate "repos/{owner}/{repo}/issues/${number}/comments" --jq ".[].body | select(contains(\"${mark}\"))")
  if [[ -z ${marks} ]]; then
    gh pr comment "${number}" --body "${mark}
Preview of the website: ${2%/}/preview/pr-${number}/

It is updated with each push, and removed when this is closed."
  fi
done
