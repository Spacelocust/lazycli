package keys

import (
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
)

// ListKeyMap are the core default keys: refresh, help, and quit.
type ListKeyMap struct {
	Refresh key.Binding
	Help    key.Binding
	Quit    key.Binding
}

func NewListKeyMap() ListKeyMap {
	return ListKeyMap{
		Refresh: key.NewBinding(
			key.WithKeys("r"),
			key.WithHelp("r", "refresh"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Quit: key.NewBinding(
			key.WithKeys("q", "esc"),
			key.WithHelp("q/esc", "quit"),
		),
	}
}

// CoreEntries returns the core default help entries in merged order.
func (k ListKeyMap) CoreEntries() []Entry {
	entries := make([]Entry, 0, 3)
	for _, b := range []key.Binding{k.Refresh, k.Help, k.Quit} {
		entries = append(entries, Entry{Binding: b, Label: b.Help().Desc, Kind: KindCore})
	}
	return entries
}

// BubblesEntries returns the Bubbles list default groups in KeyMap order.
// Duplicate groups are coalesced later by NewModel.
func BubblesEntries(km list.KeyMap) []Entry {
	groups := []key.Binding{
		km.CursorUp, km.CursorDown, km.NextPage, km.PrevPage,
		km.GoToStart, km.GoToEnd,
		km.Filter, km.ClearFilter,
		km.CancelWhileFiltering, km.AcceptWhileFiltering,
		km.ShowFullHelp, km.CloseFullHelp,
		km.Quit, km.ForceQuit,
	}
	entries := make([]Entry, 0, len(groups))
	for _, b := range groups {
		entries = append(entries, Entry{Binding: b, Label: b.Help().Desc, Kind: KindBubbles})
	}
	return entries
}
