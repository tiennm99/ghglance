#!/bin/sh
# Entrypoint for the ghglance GitHub Action.
# Inputs are passed via INPUT_* environment variables (set by the Action runtime).
# This script translates them into ghglance CLI flags and, unless turned off,
# commits the generated SVGs back to the repository.

set -eu

user="${INPUT_USER:-}"
token="${INPUT_TOKEN:-${GITHUB_TOKEN:-}}"
out="${INPUT_OUT:-output}"
themes="${INPUT_THEMES:-dracula}"
tz="${INPUT_TZ:-UTC}"
start_of_week="${INPUT_START_OF_WEEK:-sunday}"
commit_changes="${INPUT_COMMIT_CHANGES:-true}"

if [ -z "$user" ]; then
  echo "::error::input 'user' is required" >&2
  exit 2
fi

if [ -z "$token" ]; then
  echo "::error::no GitHub token: the secret passed to 'token' is missing or empty" >&2
  exit 2
fi

mkdir -p "$out"

echo "Running ghglance for user=$user themes=$themes out=$out"
ghglance \
  -user "$user" \
  -token "$token" \
  -out "$out" \
  -themes "$themes" \
  -tz "$tz" \
  -start-of-week "$start_of_week"

if [ "$commit_changes" = "true" ]; then
  workspace="${GITHUB_WORKSPACE:-/github/workspace}"
  cd "$workspace"
  git config --global --add safe.directory "$workspace"
  git config user.name "github-actions[bot]"
  git config user.email "41898282+github-actions[bot]@users.noreply.github.com"

  git add "$out"
  if git diff --cached --quiet; then
    echo "No card changes to commit."
  else
    git commit -m "chore: update ghglance cards"
    # Another workflow may have pushed while the cards were being fetched.
    git push origin HEAD || {
      git pull --rebase --autostash origin "$(git rev-parse --abbrev-ref HEAD)"
      git push origin HEAD
    }
  fi
fi
