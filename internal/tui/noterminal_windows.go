package tui

// noTerminalReason says, as far as it is known, why the terminal UI could
// not be started.
//
// The UI library opens the console itself (CONIN$ and CONOUT$), so
// redirecting the input or the output does not stop it; it fails if the
// program has no console. TERM is not used on Windows.
func noTerminalReason() string {
	return "no console to draw on"
}
