package tui

// StartupPromptMsg carries a CLI-provided trailing prompt to be executed once
// the App event loop is ready.
type StartupPromptMsg struct {
	Prompt string
}

// DoctorResultMsg delivers a completed /doctor report to the TUI event loop.
type DoctorResultMsg struct {
	Report     string
	SessionID  string
	Generation uint64
}
