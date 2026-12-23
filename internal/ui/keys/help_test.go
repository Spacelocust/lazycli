package keys_test

import (
	"testing"

	"github.com/charmbracelet/bubbles/list"

	"github.com/Spacelocust/lazycli/internal/config"
	"github.com/Spacelocust/lazycli/internal/ui/keys"
)

// liveDefaults builds the render-time default entries the way models.List
// does for the Help overlay: core entries with their Help overlay labels
// first, then the Bubbles list defaults carrying the underlying List's
// current enabled state.
func liveDefaults(km list.KeyMap) []keys.Entry {
	lk := keys.NewListKeyMap()
	defaults := lk.CoreOverlayEntries()
	return append(defaults, keys.BubblesEntries(km)...)
}

func TestCoreOverlayEntriesUseOverlayLabels(t *testing.T) {
	lk := keys.NewListKeyMap()
	short := lk.CoreEntries()
	full := lk.CoreOverlayEntries()

	if len(full) != len(short) {
		t.Fatalf("CoreOverlayEntries() returned %d entries, want %d like CoreEntries()", len(full), len(short))
	}
	for i := range short {
		if got, want := full[i].Binding.Keys(), short[i].Binding.Keys(); !equalStrings(got, want) {
			t.Errorf("entry %d keys = %v, want the same merge keys %v as CoreEntries()", i, got, want)
		}
		if full[i].Kind != keys.KindCore {
			t.Errorf("entry %d kind = %v, want KindCore", i, full[i].Kind)
		}
	}
	for _, want := range []struct{ key, desc string }{{"r", "refresh"}, {"?", "toggle help"}, {"q/esc", "quit"}} {
		found := false
		for _, e := range full {
			if e.Binding.Help().Key == want.key {
				found = true
				if e.Binding.Help().Desc != want.desc || e.Label != want.desc {
					t.Errorf("core entry %q desc/label = %q/%q, want %q", want.key, e.Binding.Help().Desc, e.Label, want.desc)
				}
			}
		}
		if !found {
			t.Errorf("CoreOverlayEntries() missing core entry %q", want.key)
		}
	}
	// The short-help labels are unchanged.
	for _, e := range short {
		if e.Binding.Help().Key == "?" && e.Binding.Help().Desc != "help" {
			t.Errorf("short-help core help desc = %q, want %q", e.Binding.Help().Desc, "help")
		}
	}
}

func TestEntryHelpRowCells(t *testing.T) {
	deleteLabel := "delete"
	model := keys.NewModel(config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "d", Label: &deleteLabel, Command: "rm -rf $0", Confirm: true},
		{Key: "o", Command: "open $0"},
	}}, liveDefaults(list.DefaultKeyMap()))

	var profileRow, blankRow, coreRow, bubblesRow *keys.HelpRow
	for _, e := range model.EnabledOverlayEntries(liveDefaults(list.DefaultKeyMap())) {
		row := e.HelpRow()
		switch {
		case e.Kind == keys.KindProfile && e.Binding.Help().Key == "d":
			profileRow = &row
		case e.Kind == keys.KindProfile && e.Binding.Help().Key == "o":
			blankRow = &row
		case e.Kind == keys.KindCore && e.Binding.Help().Key == "r":
			coreRow = &row
		case e.Kind == keys.KindBubbles && e.Binding.Help().Desc == "up":
			bubblesRow = &row
		}
	}
	if profileRow == nil || blankRow == nil || coreRow == nil || bubblesRow == nil {
		t.Fatal("EnabledOverlayEntries() missing expected entries")
	}

	if got, want := *profileRow, (keys.HelpRow{Key: "d", HelpOrCommand: "delete", Command: "rm -rf $0", Confirm: "yes"}); got != want {
		t.Errorf("Profile confirm row = %+v, want %+v", got, want)
	}
	// A blank label falls back to the command in the help-or-command cell.
	if got, want := *blankRow, (keys.HelpRow{Key: "o", HelpOrCommand: "open $0", Command: "open $0", Confirm: "no"}); got != want {
		t.Errorf("Profile blank-label row = %+v, want %+v", got, want)
	}
	// Non-action entries carry an em dash in the command and confirmation
	// cells rather than fake action metadata.
	if got, want := *coreRow, (keys.HelpRow{Key: "r", HelpOrCommand: "refresh", Command: "—", Confirm: "—"}); got != want {
		t.Errorf("core row = %+v, want %+v", got, want)
	}
	if got, want := *bubblesRow, (keys.HelpRow{Key: "↑/k", HelpOrCommand: "up", Command: "—", Confirm: "—"}); got != want {
		t.Errorf("Bubbles row = %+v, want %+v", got, want)
	}
}

// TestEnabledOverlayEntriesEvaluatesEnabledEntriesAtRenderTime proves the
// Help overlay omits entries disabled in the underlying idle List (filter
// bindings while filtering is disabled, pagination bindings without multiple
// pages) while keeping every enabled entry — Profile actions included — in
// merged order. Modal suspension hides nothing: the query only looks at the
// underlying List's enabled state.
func TestEnabledOverlayEntriesEvaluatesEnabledEntriesAtRenderTime(t *testing.T) {
	profile := config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "d", Command: "rm -rf $0", Confirm: true},
		{Key: "o", Command: "open $0"},
	}}
	model := keys.NewModel(profile, liveDefaults(list.DefaultKeyMap()))

	// Underlying List with items on a single page and filtering disabled:
	// cursor and go-to bindings enabled, pagination and filter bindings
	// disabled.
	km := list.DefaultKeyMap()
	km.NextPage.SetEnabled(false)
	km.PrevPage.SetEnabled(false)
	km.Filter.SetEnabled(false)
	km.ClearFilter.SetEnabled(false)
	km.CancelWhileFiltering.SetEnabled(false)
	km.AcceptWhileFiltering.SetEnabled(false)

	entries := model.EnabledOverlayEntries(liveDefaults(km))
	var descs []string
	for _, e := range entries {
		descs = append(descs, e.Binding.Help().Desc)
		if !e.Binding.Enabled() {
			t.Errorf("EnabledOverlayEntries() returned disabled entry %q", e.Binding.Help().Key)
		}
	}
	for _, omitted := range []string{"next page", "prev page", "filter", "clear filter", "cancel", "apply filter"} {
		for _, d := range descs {
			if d == omitted {
				t.Errorf("EnabledOverlayEntries() contains %q, want entries disabled in the underlying List omitted: %v", omitted, descs)
			}
		}
	}
	// Enabled entries survive in merged order: core defaults first, then the
	// remaining Bubbles defaults, with the conflicted Profile d entry in its
	// default slot and the new Profile o entry last.
	want := []string{"refresh", "toggle help", "quit", "up", "down", "rm -rf $0", "go to start", "go to end", "open $0"}
	if !equalStrings(descs, want) {
		t.Errorf("EnabledOverlayEntries() descs = %v, want %v", descs, want)
	}

	// With multiple pages the pagination groups are enabled again and keep
	// their merged slots: the Profile d entry sits in the next-page group's
	// slot, the surviving groups follow in KeyMap order, and the new Profile
	// o entry stays last.
	km.NextPage.SetEnabled(true)
	km.PrevPage.SetEnabled(true)
	entries = model.EnabledOverlayEntries(liveDefaults(km))
	descs = descs[:0]
	for _, e := range entries {
		descs = append(descs, e.Binding.Help().Desc)
	}
	want = []string{"refresh", "toggle help", "quit", "up", "down", "rm -rf $0", "next page", "prev page", "go to start", "go to end", "open $0"}
	if !equalStrings(descs, want) {
		t.Errorf("EnabledOverlayEntries() with pages descs = %v, want %v", descs, want)
	}
}

// TestEnabledOverlayEntriesKeepsSuspendedButEnabledEntries proves modal
// suspension hides nothing: every entry enabled in the underlying idle List
// is returned even though the overlay suspends Profile actions and refresh
// while open.
func TestEnabledOverlayEntriesKeepsSuspendedButEnabledEntries(t *testing.T) {
	profile := config.Profile{Name: "ls", KeyBindings: []config.KeyBinding{
		{Key: "d", Command: "rm -rf $0"},
	}}
	model := keys.NewModel(profile, liveDefaults(list.DefaultKeyMap()))
	entries := model.EnabledOverlayEntries(liveDefaults(list.DefaultKeyMap()))
	var keys_ []string
	for _, e := range entries {
		keys_ = append(keys_, e.Binding.Help().Key)
	}
	for _, want := range []string{"r", "?", "q/esc", "d"} {
		found := false
		for _, k := range keys_ {
			if k == want {
				found = true
			}
		}
		if !found {
			t.Errorf("EnabledOverlayEntries() keys = %v, want the enabled entry %q kept despite modal suspension", keys_, want)
		}
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
