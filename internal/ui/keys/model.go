package keys

import (
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Spacelocust/lazycli/internal/config"
)

// Kind classifies a merged help entry by its source.
type Kind int

const (
	// KindCore marks a core default entry (refresh, help, quit).
	KindCore Kind = iota
	// KindBubbles marks a Bubbles list default entry.
	KindBubbles
	// KindProfile marks a Profile Key binding entry.
	KindProfile
)

// Entry is one merged help entry with the metadata action dispatch,
// confirmation, and help need. Default entries carry no Command; Profile
// entries carry their Key binding's command and confirmation metadata.
type Entry struct {
	Binding     key.Binding
	Label       string
	Command     string
	Confirm     bool
	Interactive bool
	Kind        Kind
}

// HelpRow is one Help overlay row's cells: key, help-or-command, command,
// and confirmation.
type HelpRow struct {
	Key           string
	HelpOrCommand string
	Command       string
	Confirm       string
}

// HelpRow returns the entry's Help overlay row cells. Non-action entries
// carry an em dash in the command and confirmation cells instead of fake
// action metadata; Profile entries carry their Key binding's command and a
// yes/no confirmation.
func (e Entry) HelpRow() HelpRow {
	row := HelpRow{
		Key:           e.Binding.Help().Key,
		HelpOrCommand: e.Label,
		Command:       "—",
		Confirm:       "—",
	}
	if e.Kind == KindProfile {
		row.Command = e.Command
		row.Confirm = "no"
		if e.Confirm {
			row.Confirm = "yes"
		}
	}
	return row
}

// Model matches Profile Key bindings for action dispatch and supplies the
// merged help entries. Profile action matching precedes core defaults and
// Bubbles defaults.
type Model struct {
	profile config.Profile
	actions []Entry
	merged  []Entry
}

// NewModel merges the Profile's Key bindings into the default entries.
// Duplicate defaults are coalesced per key before Profile merging. A Profile
// key that conflicts with a default group removes only that key from the
// group, updates the group's key text, and takes the group's merge slot;
// Profile entries that claim no default key append in config order.
func NewModel(profile config.Profile, defaults []Entry) Model {
	merged := coalesceDefaults(defaults)
	m := Model{profile: profile}
	var fresh []Entry
	for _, binding := range profile.KeyBindings {
		entry := newProfileEntry(binding)
		m.actions = append(m.actions, entry)
		slot := claimSlot(merged, binding.Key)
		if slot < 0 {
			fresh = append(fresh, entry)
			continue
		}
		merged = removeKey(merged, slot, binding.Key)
		merged = insertEntry(merged, slot, entry)
	}
	m.merged = append(merged, fresh...)
	return m
}

// ActionFor returns the Profile Key binding matching the key message, if any.
// Matching is case-sensitive, uses the exact Bubble Tea key names, and
// considers Profile actions only, never default entries.
func (m Model) ActionFor(msg tea.KeyMsg) (Entry, bool) {
	for _, entry := range m.actions {
		if key.Matches(msg, entry.Binding) {
			return entry, true
		}
	}
	return Entry{}, false
}

// ShortHelp returns the core and Profile entry bindings in merged order for
// the idle short help line. Bubbles defaults are documented in the Help
// overlay only, and filtering never reorders the remaining entries.
func (m Model) ShortHelp() []key.Binding {
	var bindings []key.Binding
	for _, e := range m.merged {
		if e.Kind == KindBubbles {
			continue
		}
		bindings = append(bindings, e.Binding)
	}
	return bindings
}

// OverlayEntries returns every merged entry in merged order: core defaults,
// remaining Bubbles defaults in KeyMap order, then Profile entries with
// conflicts in their default slots and new entries in config order.
func (m Model) OverlayEntries() []Entry {
	return append([]Entry(nil), m.merged...)
}

// EnabledOverlayEntries re-merges the Profile into liveDefaults — the core
// and Bubbles default entries carrying the underlying List's current enabled
// state — and returns the merged entries enabled there, in merged order.
// Entries disabled in the underlying idle List (filter bindings while
// filtering is disabled, pagination bindings without multiple pages) are
// omitted. Modal suspension hides nothing: only the underlying List's
// enabled state filters entries, so suspended-but-enabled Profile, refresh,
// and help entries remain documented while the Help overlay is open.
func (m Model) EnabledOverlayEntries(liveDefaults []Entry) []Entry {
	merged := NewModel(m.profile, liveDefaults).OverlayEntries()
	entries := make([]Entry, 0, len(merged))
	for _, e := range merged {
		if !e.Binding.Enabled() {
			continue
		}
		entries = append(entries, e)
	}
	return entries
}

// coalesceDefaults claims each default key for the first group that has it,
// strips claimed keys from later groups, and drops groups left empty or
// without help text. A group that loses no key keeps its original help key
// text; only a group whose keys changed gets its key text re-derived.
func coalesceDefaults(defaults []Entry) []Entry {
	claimed := make(map[string]bool)
	merged := make([]Entry, 0, len(defaults))
	for _, e := range defaults {
		if e.Binding.Help().Desc == "" {
			continue
		}
		var keys []string
		changed := false
		for _, k := range e.Binding.Keys() {
			if claimed[k] {
				changed = true
				continue
			}
			claimed[k] = true
			keys = append(keys, k)
		}
		if len(keys) == 0 {
			continue
		}
		if changed {
			e = withKeys(e, keys)
		}
		merged = append(merged, e)
	}
	return merged
}

// claimSlot returns the index of the merged group currently claiming key k.
func claimSlot(entries []Entry, k string) int {
	for i, e := range entries {
		for _, ek := range e.Binding.Keys() {
			if ek == k {
				return i
			}
		}
	}
	return -1
}

// removeKey removes key k from the group at slot, updating its key text, and
// drops the group when no keys remain.
func removeKey(entries []Entry, slot int, k string) []Entry {
	e := entries[slot]
	keys := make([]string, 0, len(e.Binding.Keys()))
	for _, ek := range e.Binding.Keys() {
		if ek != k {
			keys = append(keys, ek)
		}
	}
	if len(keys) == 0 {
		return append(entries[:slot], entries[slot+1:]...)
	}
	entries[slot] = withKeys(e, keys)
	return entries
}

// insertEntry inserts e at slot, shifting the group that held the slot one
// position later.
func insertEntry(entries []Entry, slot int, e Entry) []Entry {
	entries = append(entries, Entry{})
	copy(entries[slot+1:], entries[slot:])
	entries[slot] = e
	return entries
}

// withKeys rebuilds a changed group's binding with its remaining keys,
// re-deriving the help key text and preserving the enabled state. Groups
// whose keys did not change keep their original help text.
func withKeys(e Entry, keys []string) Entry {
	b := key.NewBinding(key.WithKeys(keys...), key.WithHelp(helpKeyText(keys), e.Binding.Help().Desc))
	b.SetEnabled(e.Binding.Enabled())
	e.Binding = b
	return e
}

// newProfileEntry builds the merged entry for one Profile Key binding. Blank
// labels fall back to the command; other labels remain verbatim.
func newProfileEntry(binding config.KeyBinding) Entry {
	label := ""
	if binding.Label != nil {
		label = *binding.Label
	}
	if strings.TrimSpace(label) == "" {
		label = binding.Command
	}
	keys := []string{binding.Key}
	return Entry{
		Binding:     key.NewBinding(key.WithKeys(keys...), key.WithHelp(helpKeyText(keys), label)),
		Label:       label,
		Command:     binding.Command,
		Confirm:     binding.Confirm,
		Interactive: binding.Interactive,
		Kind:        KindProfile,
	}
}

// helpNames are the display forms used in help key text for named keys.
// pgdown is the accepted key name; pgdn appears only in help text.
var helpNames = map[string]string{
	"up": "↑", "down": "↓", "left": "←", "right": "→",
	"pgdown": "pgdn",
}

// helpKeyText derives a group's help key text from its current keys so that
// removing a conflicting key updates the documented text.
func helpKeyText(keys []string) string {
	names := make([]string, len(keys))
	for i, k := range keys {
		if name, ok := helpNames[k]; ok {
			names[i] = name
		} else {
			names[i] = k
		}
	}
	return strings.Join(names, "/")
}
