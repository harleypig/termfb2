#!/usr/bin/env bash
# Prints what go test shows without -json, from the output of go test -json:
# the build errors, the lines of each package, and the output of the tests
# that failed. The output of the tests that passed or were skipped is left
# out; the table of skipped tests (skipped-tests.sh) gives their reasons.
#
#   scripts/ci/test-output.sh test.json

set -euo pipefail

if (($# != 1)); then
  echo "usage: $0 test.json" >&2
  exit 2
fi

jq -rj --slurp '
  [.[] | select(.Action == "fail" and .Test) | [.Package, .Test]] as $failed
  | map(select(.Action == "build-output"
      or (.Action == "output" and (.Test == null or ([.Package, .Test] | IN($failed[]))))))
  | group_by(.Package)[] | .[].Output' "$1"
