package keys_test

import (
	"testing"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Spacelocust/lazycli/internal/config"
	"github.com/Spacelocust/lazycli/internal/ui/keys"
)

// newMergedModel builds the keys model the way models.NewList does: core
// defaults first, then the Bubbles list defaults in KeyMap order.
func newMergedModel(profile config.Profile) keys.Model {
	lk := keys.NewListKeyMap()
	defaults := append(lk.CoreEntries(), keys.BubblesEntries(list.DefaultKeyMap())...)
	return keys.NewModel(profile, defaults)
}

func entryKeys(entries []keys.Entry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Binding.Help().Key
	}
	return out
}

func entryDescs(entries []keys.Entry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Binding.Help().Desc
	}
	return out
}

func entryKinds(entries []keys.Entry) []keys.Kind {
	out := make([]keys.Kind, len(entries))
	for i, e := range entries {
		out[i] = e.Kind
	}
	return out
}

func bindingKeys(bindings []key.Binding) []string {
	out := make([]string, len(bindings))
	for i, b := range bindings {
		out[i] = b.Help().Key
	}
	return out
}

func bindingDescs(bindings []key.Binding) []string {
	out := make([]string, len(bindings))
	for i, b := range bindings {
		out[i] = b.Help().Desc
	}
	return out
}

func assertEqual[T comparable](t *testing.T, what string, got, want []T) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s = %v, want %v", what, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s = %v, want %v (first difference at index %d)", what, got, want, i)
		}
	}
}

func countEntriesClaiming(entries []keys.Entry, k string) int {
	n := 0
	for _, e := range entries {
		for _, ek := range e.Binding.Keys() {
			if ek == k {
				n++
				break
			}
		}
	}
	return n
}

func TestNewModelCoalescesDuplicateDefaults(t *testing.T) {
	model := newMergedModel(config.Profile{Name: "read-only"})
	entries := model.OverlayEntries()

	// q, esc, and ? are each claimed by exactly one surviving default entry:
	// the core quit and core help entries absorb the duplicate Bubbles groups.
	for _, k := range []string{"q", "esc", "?"} {
		if got := countEntriesClaiming(entries, k); got != 1 {
			t.Errorf("entries claiming %q = %d, want exactly 1 after coalescing", k, got)
		}
	}
	for _, e := range entries {
		if e.Binding.Help().Desc == "" {
			t.Errorf("entry %q has no help description, want undocumented defaults omitted", e.Binding.Help().Key)
		}
		if e.Kind == keys.KindBubbles {
			for _, k := range e.Binding.Keys() {
				if k == "q" || k == "esc" || k == "?" {
					t.Errorf("Bubbles default entry %q still claims coalesced key %q", e.Binding.Help().Key, k)
				}
			}
		}
	}

	// Groups that lost no key keep Bubbles' original help key text; only a
	// group whose keys changed gets re-derived text.
	keyText := map[string]string{}
	for _, e := range entries {
		keyText[e.Binding.Help().Desc] = e.Binding.Help().Key
	}
	for desc, want := range map[string]string{
		"next page":    "→/l/pgdn",
		"prev page":    "←/h/pgup",
		"go to start":  "g/home",
		"go to end":    "G/end",
		"apply filter": "enter/tab/shift+tab/ctrl+k/ctrl+j",
	} {
		if got := keyText[desc]; got != want {
			t.Errorf("%q key text = %q, want %q", desc, got, want)
		}
	}

	// Partial overlaps between defaults are coalesced per key as well: the
	// apply-filter group loses up/down to the cursor groups but keeps its
	// remaining keys grouped and documented.
	for _, e := range entries {
		if e.Binding.Help().Desc == "apply filter" {
			assertEqual(t, "apply filter keys", e.Binding.Keys(),
				[]string{"enter", "tab", "shift+tab", "ctrl+k", "ctrl+j"})
			return
		}
	}
	t.Error("no apply-filter default entry survived coalescing")
}

func TestNewModelMergedOrderWithGroupedConflicts(t *testing.T) {
	deleteLabel, moveLabel := "delete", "move"
	model := newMergedModel(config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "d", Label: &deleteLabel, Command: "rm -rf $0", Confirm: true},
		{Key: "o", Command: "open $0"},
		{Key: "u", Label: &moveLabel, Command: "cd $0"},
	}})

	entries := model.OverlayEntries()
	// Core r/?/quit defaults first, remaining Bubbles defaults in KeyMap
	// order, conflicted Profile entries in their default group slots, and the
	// new Profile entry appended last in config order.
	assertEqual(t, "merged key text", entryKeys(entries), []string{
		"r", "?", "q/esc",
		"↑/k", "↓/j",
		"d", "→/l/pgdn/f",
		"u", "←/h/pgup/b",
		"g/home", "G/end",
		"/",
		"enter/tab/shift+tab/ctrl+k/ctrl+j",
		"o",
	})
	assertEqual(t, "merged descriptions", entryDescs(entries), []string{
		"refresh", "help", "quit",
		"up", "down",
		"delete", "next page",
		"move", "prev page",
		"go to start", "go to end",
		"filter",
		"apply filter",
		"open $0",
	})
	assertEqual(t, "merged kinds", entryKinds(entries), []keys.Kind{
		keys.KindCore, keys.KindCore, keys.KindCore,
		keys.KindBubbles, keys.KindBubbles,
		keys.KindProfile, keys.KindBubbles,
		keys.KindProfile, keys.KindBubbles,
		keys.KindBubbles, keys.KindBubbles,
		keys.KindBubbles,
		keys.KindBubbles,
		keys.KindProfile,
	})

	// A partial conflict removes only the conflicting key from the group;
	// the remaining pagination keys stay grouped and documented.
	nextPage := entries[6]
	assertEqual(t, "next-page keys after the d conflict", nextPage.Binding.Keys(),
		[]string{"right", "l", "pgdown", "f"})
	prevPage := entries[8]
	assertEqual(t, "prev-page keys after the u conflict", prevPage.Binding.Keys(),
		[]string{"left", "h", "pgup", "b"})

	// Profile metadata survives the merge, and the blank label falls back to
	// the command.
	d := entries[5]
	if d.Label != "delete" || d.Command != "rm -rf $0" || !d.Confirm {
		t.Errorf("d entry = %+v, want label delete, command rm -rf $0, confirm true", d)
	}
	o := entries[13]
	if o.Label != "open $0" || o.Command != "open $0" {
		t.Errorf("o entry = %+v, want the blank label to fall back to the command", o)
	}
	for _, e := range entries {
		if e.Kind != keys.KindProfile && e.Command != "" {
			t.Errorf("default entry %q has command %q, want non-action entries to carry no command", e.Binding.Help().Key, e.Command)
		}
	}

	// Short help contains only Profile plus core entries, in merged order.
	short := model.ShortHelp()
	assertEqual(t, "short help keys", bindingKeys(short), []string{"r", "?", "q/esc", "d", "u", "o"})
	assertEqual(t, "short help descriptions", bindingDescs(short),
		[]string{"refresh", "help", "quit", "delete", "move", "open $0"})
}

func TestNewModelSingleKeyGroupConflicts(t *testing.T) {
	model := newMergedModel(config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "r", Command: "top"},
		{Key: "q", Command: "echo q"},
	}})
	entries := model.OverlayEntries()

	// The Profile entry takes the emptied refresh group's slot, and the quit
	// group keeps only esc with updated key text.
	if entries[0].Kind != keys.KindProfile || entries[0].Binding.Help().Key != "r" {
		t.Errorf("first entry = %+v, want the Profile r entry in the refresh slot", entries[0])
	}
	if entries[0].Label != "top" {
		t.Errorf("Profile r label = %q, want the command fallback %q", entries[0].Label, "top")
	}
	if entries[2].Kind != keys.KindProfile || entries[2].Binding.Help().Key != "q" {
		t.Errorf("third entry = %+v, want the Profile q entry in the quit slot", entries[2])
	}
	quit := entries[3]
	if quit.Kind != keys.KindCore || quit.Binding.Help().Key != "esc" || quit.Binding.Help().Desc != "quit" {
		t.Errorf("quit group after the q conflict = %+v, want core esc quit", quit)
	}
	assertEqual(t, "quit group keys after the q conflict", quit.Binding.Keys(), []string{"esc"})
	for _, k := range []string{"r", "q"} {
		if got := countEntriesClaiming(entries, k); got != 1 {
			t.Errorf("entries claiming %q = %d, want exactly 1", k, got)
		}
	}

	short := model.ShortHelp()
	assertEqual(t, "short help keys", bindingKeys(short), []string{"r", "?", "q", "esc"})
	assertEqual(t, "short help descriptions", bindingDescs(short), []string{"top", "help", "echo q", "quit"})
}

func TestNewModelPartialConflictUpdatesGroupKeyText(t *testing.T) {
	model := newMergedModel(config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "l", Command: "less $0"},
	}})
	entries := model.OverlayEntries()

	var profileIdx, groupIdx = -1, -1
	for i, e := range entries {
		if e.Kind == keys.KindProfile {
			profileIdx = i
		}
		if e.Binding.Help().Desc == "next page" {
			groupIdx = i
		}
	}
	if profileIdx < 0 || groupIdx < 0 {
		t.Fatalf("entries = %v, want the Profile l entry and the next-page group", entryKeys(entries))
	}
	if profileIdx != groupIdx-1 {
		t.Errorf("Profile entry index = %d, group index = %d, want the Profile entry at the group's merge slot", profileIdx, groupIdx)
	}
	group := entries[groupIdx]
	assertEqual(t, "next-page keys after the l conflict", group.Binding.Keys(),
		[]string{"right", "pgdown", "f", "d"})
	if got := group.Binding.Help().Key; got != "→/pgdn/f/d" {
		t.Errorf("next-page key text = %q, want %q after removing l", got, "→/pgdn/f/d")
	}
	// Remaining rune keys stay actionable through the group binding, and the
	// conflicted key no longer matches it.
	for _, r := range []rune{'f', 'd'} {
		if !key.Matches(keyRunes(r), group.Binding) {
			t.Errorf("remaining key %q no longer matches the group binding", string(r))
		}
	}
	if key.Matches(keyRunes('l'), group.Binding) {
		t.Error("conflicted key l still matches the next-page group binding")
	}
}

func TestActionForMatchesProfileKeysOnly(t *testing.T) {
	model := newMergedModel(config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "d", Command: "rm -rf $0"},
	}})

	// j, esc, and ? are documented defaults, not Profile actions.
	for _, msg := range []tea.KeyMsg{keyRunes('j'), {Type: tea.KeyEsc}, keyRunes('?')} {
		if _, ok := model.ActionFor(msg); ok {
			t.Errorf("ActionFor(%q) matched a default key, want Profile actions only", msg.String())
		}
	}
	if _, ok := model.ActionFor(keyRunes('d')); !ok {
		t.Error("ActionFor(d) = no match, want the Profile d Key binding")
	}
}

func TestNewModelLabelFallbackAndMetadata(t *testing.T) {
	blank, verbatim := "  ", "  keep me  "
	model := newMergedModel(config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "a", Command: "cmd a"},
		{Key: "b", Label: &blank, Command: "cmd b"},
		{Key: "c", Label: &verbatim, Command: "cmd c"},
		{Key: "d", Command: "cmd d", Confirm: true, Interactive: true},
	}})

	var byKey = map[string]keys.Entry{}
	for _, e := range model.OverlayEntries() {
		if e.Kind == keys.KindProfile {
			byKey[e.Binding.Help().Key] = e
		}
	}
	for key, want := range map[string]string{"a": "cmd a", "b": "cmd b", "c": "  keep me  "} {
		e, ok := byKey[key]
		if !ok {
			t.Fatalf("no Profile entry for key %q", key)
		}
		if e.Label != want || e.Binding.Help().Desc != want {
			t.Errorf("key %q label = %q (help desc %q), want %q", key, e.Label, e.Binding.Help().Desc, want)
		}
	}
	d := byKey["d"]
	if !d.Confirm || !d.Interactive {
		t.Errorf("d entry confirm/interactive = %v/%v, want true/true", d.Confirm, d.Interactive)
	}
}
