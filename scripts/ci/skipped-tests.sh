#!/usr/bin/env bash
# Writes the table of the tests that were skipped, with the reason each
# gives, from the output of go test -json.
#
#   scripts/ci/skipped-tests.sh TITLE test.json
#
# A test that is skipped everywhere looks the same as one that passes unless
# it is listed. Every workflow that runs tests calls this after its test
# step, also after a failed one; the table goes to standard output and, in a
# workflow, to the job summary.

set -euo pipefail

if (($# != 2)); then
  echo "usage: $0 TITLE test.json" >&2
  exit 2
fi

title=$1
json=$2

table=$(
  echo "### $title"

  # The reason of a skip is what the test printed, without the lines go test
  # writes itself ("=== RUN", "--- SKIP"). A | in it would end a cell.
  jq -r --slurp '
    . as $all
    | [.[] | select(.Action == "skip" and .Test)] as $skips
    | if $skips == [] then "None."
      else "| Package | Test | Reason |", "|---|---|---|",
        ($skips[] | . as $s
          | [$all[] | select(.Action == "output" and .Package == $s.Package and .Test == $s.Test)
              | .Output | select(test("^\\s*(=== |--- )") | not) | gsub("^\\s+|\\s+$"; "")]
          | join(" ") | gsub("\\|"; "\\|") as $why
          | "| \($s.Package | sub("^github.com/harleypig/termreader/"; "")) | \($s.Test) | \($why) |")
      end' "$json"
)

echo "$table"

if [[ -n ${GITHUB_STEP_SUMMARY:-} ]]; then
  echo "$table" >>"$GITHUB_STEP_SUMMARY"
fi
