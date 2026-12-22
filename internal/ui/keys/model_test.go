package keys_test

import (
	"testing"

	"github.com/Spacelocust/lazycli/internal/config"
	"github.com/Spacelocust/lazycli/internal/ui/keys"
	tea "github.com/charmbracelet/bubbletea"
)

func keyRunes(r rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
}

func TestActionForMatchesProfileKeyBindings(t *testing.T) {
	label := "copy"
	model := keys.NewModel(config.Profile{
		Name: "ls",
		KeyBindings: []config.KeyBinding{
			{Key: "d", Label: &label, Command: "cp $0 /tmp", Confirm: true},
			{Key: "enter", Command: "top", Interactive: true},
		},
	}, nil)

	entry, ok := model.ActionFor(keyRunes('d'))
	if !ok {
		t.Fatal("ActionFor(d) = no match, want the d Key binding")
	}
	if entry.Command != "cp $0 /tmp" {
		t.Errorf("Command = %q, want %q", entry.Command, "cp $0 /tmp")
	}
	if entry.Label != "copy" {
		t.Errorf("Label = %q, want %q", entry.Label, "copy")
	}
	if !entry.Confirm {
		t.Error("Confirm = false, want true")
	}
	if entry.Interactive {
		t.Error("Interactive = true, want false")
	}

	entry, ok = model.ActionFor(tea.KeyMsg{Type: tea.KeyEnter})
	if !ok {
		t.Fatal("ActionFor(enter) = no match, want the enter Key binding")
	}
	if !entry.Interactive {
		t.Error("Interactive = false, want true for the enter binding")
	}
	if entry.Confirm {
		t.Error("Confirm = true, want false for the enter binding")
	}
}

func TestActionForMatchesCuratedNamedKeys(t *testing.T) {
	model := keys.NewModel(config.Profile{
		Name: "ls",
		KeyBindings: []config.KeyBinding{
			{Key: "f5", Command: "top"},
			{Key: "pgdown", Command: "top"},
		},
	}, nil)
	if _, ok := model.ActionFor(tea.KeyMsg{Type: tea.KeyF5}); !ok {
		t.Error("ActionFor(f5) = no match, want the f5 Key binding")
	}
	if _, ok := model.ActionFor(tea.KeyMsg{Type: tea.KeyPgDown}); !ok {
		t.Error("ActionFor(pgdown) = no match, want the pgdown Key binding")
	}
}

func TestActionForIsCaseSensitive(t *testing.T) {
	model := keys.NewModel(config.Profile{
		Name:        "ls",
		KeyBindings: []config.KeyBinding{{Key: "d", Command: "top"}},
	}, nil)
	if _, ok := model.ActionFor(keyRunes('D')); ok {
		t.Error("ActionFor(D) matched the lowercase d Key binding, want case-sensitive matching")
	}

	upper := keys.NewModel(config.Profile{
		Name:        "ls",
		KeyBindings: []config.KeyBinding{{Key: "D", Command: "top"}},
	}, nil)
	if _, ok := upper.ActionFor(keyRunes('D')); !ok {
		t.Error("ActionFor(D) = no match, want the uppercase D Key binding")
	}
	if _, ok := upper.ActionFor(keyRunes('d')); ok {
		t.Error("ActionFor(d) matched the uppercase D Key binding, want case-sensitive matching")
	}
}

func TestActionForReturnsNoMatchForUnboundKeys(t *testing.T) {
	model := keys.NewModel(config.Profile{
		Name:        "ls",
		KeyBindings: []config.KeyBinding{{Key: "d", Command: "top"}},
	}, nil)
	for _, msg := range []tea.KeyMsg{keyRunes('x'), {Type: tea.KeyEsc}, {Type: tea.KeyEnter}} {
		if _, ok := model.ActionFor(msg); ok {
			t.Errorf("ActionFor(%q) = match, want no match", msg.String())
		}
	}

	empty := keys.NewModel(config.Profile{Name: "read-only"}, nil)
	if _, ok := empty.ActionFor(keyRunes('d')); ok {
		t.Error("ActionFor(d) matched a Profile without Key bindings, want no match")
	}
}
