#!/usr/bin/env bash
# Runs the terminal tests (internal/termtest): the real program in a real
# terminal.
#
#   scripts/terminal-tests.sh [wsl | console | both] [go test flags]
#   scripts/terminal-tests.sh -run TestLibrary
#   scripts/terminal-tests.sh console -run TestLibrary
#
# On Linux and macOS the tests run directly, in tmux.
#
# On Windows (Git Bash) there are two terminals to test:
#
#   wsl      the Linux build in tmux in the Windows Subsystem for Linux,
#            which is how the program meets a terminal on the other systems.
#            The program and the tests are built here, so the subsystem needs
#            tmux but not Go. This is what runs if nothing is said.
#   console  the Windows build in a pseudo-console. It needs nothing but Go;
#            it is the same as
#            go test -tags terminal ./internal/termtest
#   both     one after the other.
#
# An environment variable of the tests (see internal/termtest/doc.go) is
# handed on to the tests wherever they run, the Linux subsystem included:
#
#   TERMREADER_KNOWN_BUGS=1  run the tests that are skipped for a known bug too
#
#   TERMREADER_KNOWN_BUGS=1 scripts/terminal-tests.sh both
set -euo pipefail

cd "$(dirname "$0")/.."

where=
case "${1:-}" in
wsl | console | both)
  where=$1
  shift
  ;;
esac

run_wsl() {
  local out=internal/termtest/.wsl
  mkdir -p "$out"
  GOOS=linux GOARCH=amd64 go build -o "$out/termreader" ./cmd/termreader
  GOOS=linux GOARCH=amd64 go test -c -tags terminal -o "$out/termtest.test" ./internal/termtest

  # C:/Users/... as the Linux subsystem sees it: /mnt/c/Users/...
  local pkg
  pkg=$(cygpath -m -l "$PWD/internal/termtest" | sed -E 's#^([A-Za-z]):#/mnt/\L\1#')

  # go test flags need the test. prefix when the test binary is run directly
  local flags=() arg
  for arg in "$@"; do
    case "$arg" in
    -test.*) flags+=("$arg") ;;
    -*) flags+=("-test.${arg#-}") ;;
    *) flags+=("$arg") ;;
    esac
  done

  # WSLENV names the variables of Windows that the Linux subsystem is given;
  # one that is not set here is not set there.
  WSLENV="${WSLENV:+$WSLENV:}TERMREADER_KNOWN_BUGS" MSYS_NO_PATHCONV=1 \
    wsl.exe --cd "$pkg" -e env "TERMREADER_BIN=$pkg/.wsl/termreader" \
    ./.wsl/termtest.test -test.v "${flags[@]}"
}

run_here() {
  go test -tags terminal -v "$@" ./internal/termtest
}

case "$(uname -s)" in
MINGW* | MSYS* | CYGWIN*)
  case "${where:-wsl}" in
  wsl) run_wsl "$@" ;;
  console) run_here "$@" ;;
  both)
    echo "== Linux build in tmux (WSL) =="
    run_wsl "$@"
    echo "== Windows build in a pseudo-console =="
    run_here "$@"
    ;;
  esac
  ;;
*)
  if [ -n "$where" ]; then
    echo "$0: \"$where\" is for Windows; here the tests run in tmux" >&2
    exit 2
  fi
  run_here "$@"
  ;;
esac
