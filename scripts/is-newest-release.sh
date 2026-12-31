#!/bin/sh
# Prints true when TAG is the highest vX.Y.Z tag starting with PREFIX, else
# false. Used by the release workflow, so that a floating tag never moves
# backwards.
#
#   sh scripts/is-newest-release.sh v4.1.0 v4.

set -eu

newest=$(git tag -l "$2*" | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -1)
[ "$newest" = "$1" ] && echo true || echo false
