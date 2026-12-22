package ui

// RefreshErrorMsg reports a failed Registered-command refresh. It is distinct
// from ActionErrorMsg so the List can show refresh-specific retry text.
type RefreshErrorMsg struct{ Err error }

// ActionErrorMsg reports a failed Action. It is distinct from RefreshErrorMsg
// so a failure never repeats the action implicitly and r stays refresh-only.
type ActionErrorMsg struct{ Err error }

// ActionSucceededMsg reports a successful Action and triggers exactly one
// Registered-command refresh with no success popup.
type ActionSucceededMsg struct{}

// HandoffDoneMsg reports a completed terminal Handoff. The Handoff adapter
// produces it only after the terminal is restored, and it carries the
// interactive child's exit result: a nil Err is a successful Interactive
// action, a non-nil Err is the visible action failure. It is distinct from
// ActionSucceededMsg and ActionErrorMsg so handoff completion is never
// confused with background completion.
type HandoffDoneMsg struct{ Err error }

// UpdateMsg carries generic value updates such as refreshed Rows.
type UpdateMsg[T any] struct{ Value T }
