package keys

import "github.com/charmbracelet/bubbles/key"

type ListKeyMap struct {
	Refresh key.Binding
}

func NewListKeyMap() ListKeyMap {
	return ListKeyMap{
		Refresh: key.NewBinding(
			key.WithKeys("r"),
			key.WithHelp("r", "refresh"),
		),
	}
}
