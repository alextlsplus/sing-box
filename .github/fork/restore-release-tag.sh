#!/usr/bin/env bash
# The version comes from `git describe --tags`. Forks do not carry the
# release tags, so tag the nearest commit that upstream tagged.
set -euo pipefail
declare -A tag_by_commit
while IFS=$'\t' read -r commit reference; do
  name=${reference#refs/tags/}
  if [[ $name == *'^{}' ]]; then
    tag_by_commit[$commit]=${name%'^{}'}
  elif [[ -z ${tag_by_commit[$commit]:-} ]]; then
    tag_by_commit[$commit]=$name
  fi
done < <(git ls-remote --tags https://github.com/SagerNet/sing-box)
found=
for commit in $(git rev-list HEAD); do
  if [[ -n ${tag_by_commit[$commit]:-} ]]; then
    git tag -f "${tag_by_commit[$commit]}" "$commit"
    found=1
    break
  fi
done
if [[ -z $found ]]; then
  echo "::error::no upstream release tag found in the last 500 commits"
  exit 1
fi
git describe --tags
