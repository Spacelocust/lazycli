package ui

type ErrorMsg struct{ Err error }
type UpdateMsg[T any] struct{ Value T }
