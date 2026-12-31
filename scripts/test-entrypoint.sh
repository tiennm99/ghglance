#!/bin/sh
# Runs entrypoint.sh with a stub ghglance against local bare remotes.
# CI and the release run it inside the built image, so it also covers the
# image's own sh and git.
#
#   sh scripts/test-entrypoint.sh [path to entrypoint.sh]

set -eu

entrypoint=$(realpath "${1:-$(dirname "$0")/../entrypoint.sh}")
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Never touch the caller's git config, and drop any inputs it has set.
export HOME="$tmp/home" GIT_CONFIG_NOSYSTEM=1
unset XDG_CONFIG_HOME GIT_CONFIG_GLOBAL INPUT_OUT INPUT_THEMES INPUT_TZ INPUT_START_OF_WEEK INPUT_COMMIT_CHANGES
mkdir -p "$HOME" "$tmp/bin"
git config --global init.defaultBranch main
git config --global user.name test
git config --global user.email test@example.com

# The stub writes $CARD, which may span lines, into one card, and checks how it is given the token.
cat > "$tmp/bin/ghglance" <<'STUB'
#!/bin/sh
echo "stub ran"
[ "$GITHUB_TOKEN" = sentinel ] || { echo "GITHUB_TOKEN is not the input token"; exit 9; }
while [ $# -gt 0 ]; do
  case "$1" in
    -token | *sentinel*) echo "the token is on the command line"; exit 9 ;;
    -out) out=$2 ;;
  esac
  shift
done
mkdir -p "$out/dracula"
echo "$CARD" > "$out/dracula/stats.svg"
STUB
chmod +x "$tmp/bin/ghglance"
export PATH="$tmp/bin:$PATH" INPUT_USER=octocat INPUT_TOKEN=sentinel GITHUB_TOKEN=other

fail() {
  echo "FAIL: $name: $1"
  cat "$tmp/log"
  exit 1
}

# start NAME: a new remote with one commit, cloned into $tmp/NAME/a and b.
start() {
  name=$1
  dir="$tmp/$1"
  mkdir "$dir"
  git init -q --bare "$dir/remote.git"
  git clone -q "$dir/remote.git" "$dir/seed" 2>/dev/null
  echo readme > "$dir/seed/README.md"
  git -C "$dir/seed" add README.md
  git -C "$dir/seed" commit -qm init
  git -C "$dir/seed" push -q origin HEAD:main
  clone a
  clone b
}

clone() { git clone -q --depth 1 "file://$dir/remote.git" "$dir/$1"; }

# run CLONE WANT_EXIT: runs the entrypoint there with $CARD as the card.
run() {
  code=0
  (cd "$dir/$1" && GITHUB_WORKSPACE="$dir/$1" sh "$entrypoint") > "$tmp/log" 2>&1 || code=$?
  [ "$code" = "$2" ] || fail "exit $code, want $2"
}

logged() { grep -qF -- "$1" "$tmp/log" || fail "log lacks: $1"; }
remote_file() { git -C "$dir/remote.git" show "main:$1" 2>/dev/null || echo none; }
commits() { git -C "$dir/remote.git" rev-list --count main; }
want_card() { [ "$(remote_file output/dracula/stats.svg)" = "$1" ] || fail "remote card is not $1"; }
want_commits() { [ "$(commits)" = "$1" ] || fail "remote has $(commits) commits, want $1"; }

export CARD=one
start first-then-unchanged
run a 0
want_card one
want_commits 2
run a 0
logged "No card changes to commit."
want_commits 2

start race-on-first-cards
CARD=one run a 0
CARD=two run b 0
want_card two
want_commits 3

start race-on-existing-cards
CARD=old run a 0
rm -rf "$dir/b"
clone b
CARD=one run a 0
CARD=two run b 0
want_card two
want_commits 4

# Two renders that differ in separate places must not be merged into one card.
start race-takes-whole-cards
card() { printf '%s\n' "$1" 1 2 3 4 5 6 "$2"; }
CARD=$(card a0 b0) run a 0
rm -rf "$dir/b"
clone b
CARD=$(card a1 b1) run a 0
CARD=$(card a2 b0) run b 0
want_card "$(card a2 b0)"

# The caller's own unpushed commit must not overwrite someone's edit.
start race-on-a-callers-file
echo bot > "$dir/a/README.md"
git -C "$dir/a" commit -qam bot
echo human > "$dir/seed/README.md"
git -C "$dir/seed" commit -qam human
git -C "$dir/seed" push -q origin HEAD:main
run a 1
[ "$(remote_file README.md)" = human ] || fail "the other push was overwritten"

start race-with-another-file
echo more >> "$dir/seed/README.md"
git -C "$dir/seed" commit -qam more
git -C "$dir/seed" push -q origin HEAD:main
run a 0
want_card one
[ "$(remote_file README.md | wc -l)" -eq 2 ] || fail "the other push was lost"

start branch-with-slash
git -C "$dir/a" checkout -qb feature/cards
run a 0
[ "$(git -C "$dir/remote.git" show feature/cards:output/dracula/stats.svg)" = one ] || fail "card not on the branch"

start root-out-commits-only-cards
echo secret > "$dir/a/creds.json"
INPUT_OUT=. run a 0
[ "$(remote_file dracula/stats.svg)" = one ] || fail "card missing"
[ "$(remote_file creds.json)" = none ] || fail "another file was committed"

# Callers rely on this step to commit what they put beside the cards.
start other-files-in-out
mkdir -p "$dir/a/my cards[1]"
echo snake > "$dir/a/my cards[1]/snake.svg"
INPUT_OUT='my cards[1]' run a 0
[ "$(remote_file 'my cards[1]/snake.svg')" = snake ] || fail "the caller's file is missing"

start ignored-cards
echo '*.svg' > "$dir/a/.git/info/exclude"
run a 0
logged "No card changes to commit."

start removed-theme
mkdir -p "$dir/a/output/nord"
echo old > "$dir/a/output/nord/stats.svg"
git -C "$dir/a" add output
git -C "$dir/a" commit -qm nord
git -C "$dir/a" push -q origin HEAD
rm -r "$dir/a/output"
run a 0
[ "$(remote_file output/nord/stats.svg)" = none ] || fail "the removed theme is still there"

start commit-off
INPUT_COMMIT_CHANGES=false run a 0
logged "cards left uncommitted"
if grep -q '::warning' "$tmp/log"; then fail "false should not warn"; fi
INPUT_COMMIT_CHANGES=yes run a 0
logged "::warning::commit_changes is 'yes'"
want_commits 1

start no-checkout
rm -rf "$dir/a/.git"
run a 2
logged "::error::no git checkout"
if grep -q 'stub ran' "$tmp/log"; then fail "fetched before the check"; fi

start detached-head
run b 0
rm -rf "$dir/a"
clone a
git -C "$dir/a" checkout -q --detach
run a 0
CARD=two run a 1
logged "::error::the checkout is not on a branch"

start missing-token
INPUT_TOKEN='' GITHUB_TOKEN='' run a 2
logged "::error::no GitHub token"

echo "entrypoint tests passed"
