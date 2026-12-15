package shared

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/wopox1337/golang-rehlds-downloader/internal/domain/entity"
)

// ContinueMsg asks the router to move from the welcome screen to the target
// OS selection screen.
type ContinueMsg struct{}

// ServerGameConfirmedMsg carries the game selected for a clean server.
type ServerGameConfirmedMsg struct{ Game entity.Game }

// ServerGameCancelledMsg returns from the game picker to components.
type ServerGameCancelledMsg struct{}

// OSConfirmedMsg carries the chosen target OS (empty = every OS) when the
// user confirms the selection on the OS screen.
type OSConfirmedMsg struct {
	TargetOS entity.OS
}

// SelectionConfirmedMsg carries the selection state when the user confirms
// the chosen components on the selection screen.
type SelectionConfirmedMsg struct {
	Components          []entity.Component
	Selected            map[int]bool
	VersionRequirements map[string]string
}

// DownloadRequestedMsg carries the confirmed components, their resolved
// releases (keyed by SourceKey) and the target OS when the user starts the
// download on the confirm screen.
type DownloadRequestedMsg struct {
	Components          []entity.Component
	Releases            map[string]entity.Release
	TargetOS            entity.OS
	VersionRequirements map[string]string
}

// BackMsg returns to the selection screen carrying the current selection so
// the user does not lose the choices made on the previous screen.
type BackMsg struct {
	Components          []entity.Component
	Selected            map[int]bool
	VersionRequirements map[string]string
}

// BackToOSMsg returns from the selection screen to the target OS screen
// carrying the current selection so nothing is lost on the way back.
type BackToOSMsg struct {
	Components          []entity.Component
	Selected            map[int]bool
	VersionRequirements map[string]string
}

// BackToWelcomeMsg returns from the target OS screen to the welcome screen.
type BackToWelcomeMsg struct{}

// QuitMsg asks the router to stop the program.
type QuitMsg struct{}

// OpenVersionScreenMsg asks the router to open the version selection screen
// for the component at the given index. The selection screen emits this
// internally when the user presses 'v'.
type OpenVersionScreenMsg struct {
	ComponentIndex      int
	Components          []entity.Component
	Selected            map[int]bool
	VersionRequirements map[string]string
}

// VersionSelectedMsg carries the chosen version back from the version screen
// to the selection screen. An empty version means "use latest" (no pin).
type VersionSelectedMsg struct {
	ComponentID string
	Version     string
}

// ViewportMsg carries the root-owned body viewport and the derived Content
// sub-rect to the active screen. The root is the single owner of terminal
// dimensions, the outer application chrome and the content size policy; screens
// lay out relative to Content only.
type ViewportMsg struct {
	Viewport Rect
	Content  Rect
}

// Quit returns a command producing QuitMsg, which the router turns into
// tea.Quit after it can blank the view.
func Quit() tea.Cmd {
	return func() tea.Msg { return QuitMsg{} }
}

// ServerEngineConfirmedMsg selects the base engine for a fresh server. Empty
// means add-ons only: the existing server tree is not replaced.
type ServerEngineConfirmedMsg struct{ Engine entity.ServerEngine }
type ServerEngineCancelledMsg struct{}

// PlanConfirmedMsg carries the exact immutable plan shown to the user.
type PlanConfirmedMsg struct{ Plan entity.DownloadPlan }
