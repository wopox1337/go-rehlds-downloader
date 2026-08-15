package appservice

// ProgressEvent is a single structured progress update for one component
// source during an install run. Status carries a terminal state such as
// "Downloaded", "Installing...", "Installed" or "Install failed"; an empty
// status means the Download bytes are still streaming.
type ProgressEvent struct {
	SourceID   string
	Downloaded int64
	Total      int64
	Status     string
}

// ProgressReporter receives ProgressEvents as an install run proceeds. It is
// invoked synchronously on the run's goroutine; implementations that need
// asynchronous consumption (e.g. a bot forwarding to a user) should buffer or
// forward the events themselves. A nil reporter disables progress callbacks.
type ProgressReporter func(ProgressEvent)
