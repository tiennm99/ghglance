#!/bin/sh
# Entrypoint for the ghglance GitHub Action.
# Inputs are passed via INPUT_* environment variables (set by the Action runtime).
# This script translates them into ghglance CLI flags and, unless turned off,
# commits the generated SVGs back to the repository.
# Tested by scripts/test-entrypoint.sh.

set -eu

user="${INPUT_USER:-}"
token="${INPUT_TOKEN:-${GITHUB_TOKEN:-}}"
out="${INPUT_OUT:-output}"
themes="${INPUT_THEMES:-dracula}"
tz="${INPUT_TZ:-UTC}"
start_of_week="${INPUT_START_OF_WEEK:-sunday}"
commit_changes="${INPUT_COMMIT_CHANGES:-true}"
workspace="${GITHUB_WORKSPACE:-/github/workspace}"

if [ -z "$user" ]; then
  echo "::error::input 'user' is required" >&2
  exit 2
fi

if [ -z "$token" ]; then
  echo "::error::no GitHub token: the secret passed to 'token' is missing or empty" >&2
  exit 2
fi

# Checked before the fetch, which takes a minute or more.
if [ "$commit_changes" = "true" ]; then
  git config --global --add safe.directory "$workspace"
  if ! git -C "$workspace" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    echo "::error::no git checkout in the workspace: add actions/checkout (without path:) before this step" >&2
    exit 2
  fi
fi

mkdir -p "$out"

echo "Running ghglance for user=$user themes=$themes out=$out"
# The token goes through the environment: any local user can read a command line.
GITHUB_TOKEN="$token" ghglance \
  -user "$user" \
  -out "$out" \
  -themes "$themes" \
  -tz "$tz" \
  -start-of-week "$start_of_week"

case "$commit_changes" in
  true) ;;
  false)
    echo "commit_changes is false: cards left uncommitted in $out"
    exit 0
    ;;
  *)
    echo "::warning::commit_changes is '$commit_changes', want true or false; nothing was committed"
    exit 0
    ;;
esac

cd "$workspace"
git config user.name "github-actions[bot]"
git config user.email "41898282+github-actions[bot]@users.noreply.github.com"

if [ "$(cd "$out" && pwd -P)" = "$(pwd -P)" ]; then
  # The cards sit at the root of the checkout: adding all of it would commit
  # whatever earlier steps left there, credentials included.
  git add -- ':(glob)*/*.svg'
else
  git add -- "$out"
fi
if git diff --cached --quiet; then
  echo "No card changes to commit."
  exit 0
fi

branch=$(git symbolic-ref --short -q HEAD) || {
  echo "::error::the checkout is not on a branch; set ref: on actions/checkout" >&2
  exit 1
}
git commit -m "chore: update ghglance cards"
# Another workflow may have pushed while the cards were being fetched. Where it
# changed the same cards, the ones just rendered win: the merge driver takes the
# whole replayed file (%B), since merging two renders line by line would make a
# card nobody rendered. A conflict in any other file still fails.
git push origin HEAD || {
  attributes=$(mktemp)
  echo '*.svg merge=ghglance' > "$attributes"
  git -c core.attributesFile="$attributes" -c merge.ghglance.driver='cp %B %A' \
    pull --rebase --autostash origin "$branch"
  git push origin HEAD
}
