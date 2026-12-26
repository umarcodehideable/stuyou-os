#!/bin/bash
# Puts result files in a branch of their own: keep.sh <branch> <token> <files...>
b=$1; t=$2; shift 2; d=$(mktemp -d); cp -f "$@" "$d/" 2>/dev/null; cd "$d" || exit 1
git init -q -b "$b"; git add -A
git -c user.name=github-actions -c user.email=41898282+github-actions[bot]@users.noreply.github.com commit -q --allow-empty -m "Result for $GITHUB_SHA"
git push -qf "https://x-access-token:$t@github.com/$GITHUB_REPOSITORY" "$b"
