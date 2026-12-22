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

// UpdateMsg carries generic value updates such as refreshed Rows.
type UpdateMsg[T any] struct{ Value T }
