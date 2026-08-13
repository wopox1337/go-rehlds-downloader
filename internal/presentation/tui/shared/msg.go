package shared

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// ContinueMsg asks the router to move from the welcome screen to the target
// OS selection screen.
type ContinueMsg struct{}

// OSConfirmedMsg carries the chosen target OS (empty = every OS) when the
// user confirms the selection on the OS screen.
type OSConfirmedMsg struct {
	TargetOS entity.OS
}

// SelectionConfirmedMsg carries the selection state when the user confirms
// the chosen components on the selection screen.
type SelectionConfirmedMsg struct {
	Components []entity.Component
	Selected   map[int]bool
}

// DownloadRequestedMsg carries the confirmed components, their resolved
// releases (keyed by SourceKey) and the target OS when the user starts the
// download on the confirm screen.
type DownloadRequestedMsg struct {
	Components []entity.Component
	Releases   map[string]entity.Release
	TargetOS   entity.OS
}

// BackMsg returns to the selection screen carrying the current selection so
// the user does not lose the choices made on the previous screen.
type BackMsg struct {
	Components []entity.Component
	Selected   map[int]bool
}

// QuitMsg asks the router to stop the program.
type QuitMsg struct{}

// Quit returns a command producing QuitMsg, which the router turns into
// tea.Quit after it can blank the view.
func Quit() tea.Cmd {
	return func() tea.Msg { return QuitMsg{} }
}
