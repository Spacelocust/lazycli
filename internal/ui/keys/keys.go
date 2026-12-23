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

// CoreEntries returns the core default help entries in merged order with
// short-help labels (r refresh, ? help, q/esc quit).
func (k ListKeyMap) CoreEntries() []Entry {
	return k.coreEntries(k.Help.Help().Desc)
}

// fullHelpToggleDesc is the core help entry's label in the Help overlay's
// full help, where it reads "toggle help" instead of the short-help "help".
const fullHelpToggleDesc = "toggle help"

// CoreFullHelpEntries returns the core default entries with their Help
// overlay full-help labels (r refresh, ? toggle help, q/esc quit). Keys and
// merge slots are identical to CoreEntries; only the help entry's label
// differs.
func (k ListKeyMap) CoreFullHelpEntries() []Entry {
	return k.coreEntries(fullHelpToggleDesc)
}

// coreEntries builds the core default entries, relabeling the help entry
// when helpDesc differs from its short-help description.
func (k ListKeyMap) coreEntries(helpDesc string) []Entry {
	help := k.Help
	if helpDesc != help.Help().Desc {
		help = key.NewBinding(
			key.WithKeys(help.Keys()...),
			key.WithHelp(help.Help().Key, helpDesc),
		)
		help.SetEnabled(k.Help.Enabled())
	}
	entries := make([]Entry, 0, 3)
	for _, b := range []key.Binding{k.Refresh, help, k.Quit} {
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
