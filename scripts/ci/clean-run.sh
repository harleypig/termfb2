#!/usr/bin/env bash
# Runs the tests so that a test which writes outside its temporary
# directories fails, and fails if a test leaves anything behind (#52).
#
#   scripts/ci/clean-run.sh [PACKAGES]      (default ./...)
#
# Each test binary is built first, with the environment as it is, into a
# directory of its own. Then, for the run:
#
# - HOME, USERPROFILE, XDG_CONFIG_HOME, XDG_DATA_HOME, XDG_CACHE_HOME,
#   AppData and LocalAppData point to fresh directories that cannot be
#   written to, and so does the directory of the test binaries: a test that
#   writes into the home directory, the system's directories or next to the
#   test binary fails there, also if it would remove the file afterwards.
# - TMPDIR points to a fresh directory that can be written to (t.TempDir
#   is in it), which must be empty again after the run.
#
# Not for the terminal tests (internal/termtest): they start the program
# with these variables set on purpose (see their TestMain). Run as root the
# directories that cannot be written to can be written to, and the check of
# them proves nothing; the script refuses to run then.

set -euo pipefail

if ((EUID == 0)); then
  echo "$0: root can write anywhere; run this as another user" >&2
  exit 2
fi

packages=("$@")
((${#packages[@]})) || packages=(./...)

root=$(mktemp -d)
trap 'chmod -R u+w "$root"; rm -rf "$root"' EXIT

read_only=(home config data cache appdata localappdata bin)
for d in "${read_only[@]}" tmp; do
  mkdir "$root/$d"
done

# Build each package's test binary; a package without tests has none.
dirs=()
tests=()
while read -r dir; do
  dirs+=("$dir")
  tests+=("$root/bin/${#tests[@]}.test")
  go test -c -o "${tests[-1]}" "$dir"
done < <(go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.Dir}}{{end}}' "${packages[@]}" | awk NF)

for d in "${read_only[@]}"; do
  chmod a-w "$root/$d"
done

status=0
for i in "${!tests[@]}"; do
  echo "== ${dirs[i]}"
  (
    cd "${dirs[i]}"
    HOME=$root/home USERPROFILE=$root/home \
      XDG_CONFIG_HOME=$root/config XDG_DATA_HOME=$root/data XDG_CACHE_HOME=$root/cache \
      AppData=$root/appdata LocalAppData=$root/localappdata TMPDIR=$root/tmp \
      "${tests[i]}" -test.count=1 -test.shuffle=on
  ) || status=1
done

for d in "${read_only[@]}" tmp; do
  left=$(cd "$root/$d" && find . -mindepth 1 ! -name '*.test' | sort)

  if [[ -n $left ]]; then
    echo "Left behind in $d:"
    echo "$left"
    status=1
  fi
done

exit "$status"
