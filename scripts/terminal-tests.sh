#!/usr/bin/env bash
# Runs the terminal tests (internal/termtest): the real program in a real
# terminal, driven through tmux.
#
#   scripts/terminal-tests.sh [go test flags]
#   scripts/terminal-tests.sh -run TestLibrary
#
# On Linux and macOS the tests run directly and need tmux. On Windows (Git
# Bash) there is no tmux, so the program and the tests are built for Linux and
# run in the Windows Subsystem for Linux, which needs tmux but not Go.
set -euo pipefail

cd "$(dirname "$0")/.."

case "$(uname -s)" in
MINGW* | MSYS* | CYGWIN*)
  out=internal/termtest/.wsl
  mkdir -p "$out"
  GOOS=linux GOARCH=amd64 go build -o "$out/termfb2" ./cmd/termfb2
  GOOS=linux GOARCH=amd64 go test -c -tags terminal -o "$out/termtest.test" ./internal/termtest

  # C:/Users/... as the Linux subsystem sees it: /mnt/c/Users/...
  pkg=$(cygpath -m -l "$PWD/internal/termtest" | sed -E 's#^([A-Za-z]):#/mnt/\L\1#')

  # go test flags need the test. prefix when the test binary is run directly
  flags=()
  for arg in "$@"; do
    case "$arg" in
    -test.*) flags+=("$arg") ;;
    -*) flags+=("-test.${arg#-}") ;;
    *) flags+=("$arg") ;;
    esac
  done

  MSYS_NO_PATHCONV=1 wsl.exe --cd "$pkg" -e env "TERMFB2_BIN=$pkg/.wsl/termfb2" \
    ./.wsl/termtest.test -test.v "${flags[@]}"
  ;;
*)
  go test -tags terminal -v "$@" ./internal/termtest
  ;;
esac
