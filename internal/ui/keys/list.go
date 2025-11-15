package keys

import "github.com/charmbracelet/bubbles/key"

type ListKeyMap struct {
	OpenEditor key.Binding
	Refresh    key.Binding
	Delete     key.Binding
}

func NewListKeyMap() *ListKeyMap {
	return &ListKeyMap{
		OpenEditor: key.NewBinding(
			key.WithKeys("e", "enter"),
			key.WithHelp("e/enter", "open"),
		),
		Refresh: key.NewBinding(
			key.WithKeys("r"),
			key.WithHelp("r", "refresh"),
		),
		Delete: key.NewBinding(
			key.WithKeys("delete"),
			key.WithHelp("delete", "delete"),
		),
	}
}
