#!/usr/bin/env bash
# Shows the coverage of each package beside that of the default branch, and
# marks a package whose coverage went down. Coverage is shown, not enforced
# (#52): a minimum counts lines that ran, not behaviour that is tested.
#
#   scripts/ci/coverage.sh [--fail-on-drop] BASE.json HEAD.json
#
# BASE.json and HEAD.json are the output of go test -cover -json (or
# -coverprofile) for the default branch and for the change. BASE.json may
# be missing or empty: the column of the default branch is empty then. The
# table goes to standard output and, in a workflow, to the job summary. The
# exit status is 0, also when a package went down, unless --fail-on-drop is
# given: then it is 1 when one did.

set -euo pipefail

fail_on_drop=0
if [[ ${1:-} == --fail-on-drop ]]; then
  fail_on_drop=1
  shift
fi

if (($# != 2)); then
  echo "usage: $0 [--fail-on-drop] BASE.json HEAD.json" >&2
  exit 2
fi

# percentages FILE: one line per package, "package percent", from the line
# go test prints for a package ("coverage: 99.5% of statements").
percentages() {
  [[ -s $1 ]] || return 0

  jq -r 'select(.Action == "output" and .Test == null)
    | .Output | capture("^ok\\s+(?<pkg>\\S+)\\s.*coverage: (?<pct>[0-9.]+)% of statements")
    | "\(.pkg | sub("^github.com/harleypig/termreader/"; "")) \(.pct)"' "$1"
}

declare -A base
while read -r pkg pct; do
  base[$pkg]=$pct
done < <(percentages "$1")

dropped=0

table=$(
  echo '### Coverage by package'
  echo
  echo '| Package | Default branch | This change | |'
  echo '|---|---:|---:|---|'

  while read -r pkg pct; do
    was=${base[$pkg]:-}
    mark=''

    if [[ -n $was ]] && awk -v a="$pct" -v b="$was" 'BEGIN { exit !(a < b) }'; then
      mark='**went down**'
      dropped=$((dropped + 1))
    fi

    echo "| $pkg | ${was:+$was%} | $pct% | $mark |"
  done < <(percentages "$2" | sort)

  echo
  echo "Packages that went down: $dropped"
)

echo "$table"

if [[ -n ${GITHUB_STEP_SUMMARY:-} ]]; then
  echo "$table" >>"$GITHUB_STEP_SUMMARY"
fi

if ((fail_on_drop)) && grep -q '^Packages that went down: [1-9]' <<<"$table"; then
  exit 1
fi
