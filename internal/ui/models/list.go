package models

import (
	"context"
	"errors"
	"os"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/Spacelocust/lazycli/internal/action"
	"github.com/Spacelocust/lazycli/internal/command"
	"github.com/Spacelocust/lazycli/internal/config"
	"github.com/Spacelocust/lazycli/internal/ui"
	"github.com/Spacelocust/lazycli/internal/ui/components"
	"github.com/Spacelocust/lazycli/internal/ui/keys"
	"github.com/Spacelocust/lazycli/internal/workspace"
)

// phase is the explicit List phase machine. Busy phases serialize action and
// refresh input so duplicate operations cannot overlap.
type phase int

const (
	phaseIdle phase = iota
	phaseRefreshing
	phaseRunning
)

// Deps are the List's injected dependencies: the Registered command used for
// refreshes, the Profile whose Key bindings dispatch Actions, the Runner that
// executes both, and the logical Workspace whose directory refreshes and
// Actions run in.
type Deps struct {
	Cmd         command.Cmd
	Profile     config.Profile
	Runner      command.Runner
	LinesToSkip int
	Workspace   *workspace.Workspace
}

type List struct {
	list        list.Model
	keys        *keys.ListKeyMap
	actions     keys.Model
	helpWidth   int
	cmd         command.Cmd
	runner      command.Runner
	workspace   *workspace.Workspace
	linesToSkip int
	phase       phase
	err         error
	actionErr   bool
	ctx         context.Context
	cancel      context.CancelFunc
}

const (
	initialWidth  = 80
	initialHeight = 30
)

func NewList(deps Deps) *List {
	l := components.NewListModel([]list.Item{}, initialWidth, initialHeight-shortHelpHeight)
	l.SetFilteringEnabled(false)
	// The List renders the merged short help line itself, below the list.
	l.SetShowHelp(false)
	lk := keys.NewListKeyMap()
	defaults := append(lk.CoreEntries(), keys.BubblesEntries(l.KeyMap)...)

	ws := deps.Workspace
	if ws == nil {
		// Compatibility wrapper: existing callers that inject no Workspace get
		// one rooted at the invocation directory.
		dir, err := os.Getwd()
		if err != nil {
			dir = "."
		}
		ws = workspace.New(dir)
	}

	ctx, cancel := context.WithCancel(context.Background())
	return &List{
		list:        l,
		keys:        &lk,
		actions:     keys.NewModel(deps.Profile, defaults),
		helpWidth:   initialWidth - shortHelpPadding,
		cmd:         deps.Cmd,
		runner:      deps.Runner,
		workspace:   ws,
		linesToSkip: deps.LinesToSkip,
		ctx:         ctx,
		cancel:      cancel,
	}
}

func (l *List) Init() tea.Cmd {
	l.phase = phaseRefreshing
	return l.refreshCmd()
}

func (l *List) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case ui.RefreshErrorMsg:
		l.phase = phaseIdle
		l.err = msg.Err
		l.actionErr = false
		return l, nil
	case ui.ActionErrorMsg:
		l.phase = phaseIdle
		l.err = msg.Err
		l.actionErr = true
		return l, nil
	case ui.ActionSucceededMsg:
		l.phase = phaseRefreshing
		l.err = nil
		l.actionErr = false
		return l, l.refreshCmd()
	case ui.UpdateMsg[[]list.Item]:
		l.phase = phaseIdle
		l.err = nil
		l.actionErr = false
		return l, l.list.SetItems(msg.Value)
	case tea.WindowSizeMsg:
		l.list.SetWidth(msg.Width)
		l.list.SetHeight(max(msg.Height-shortHelpHeight, 1))
		l.helpWidth = max(msg.Width-shortHelpPadding, 0)
		return l, nil
	case tea.KeyMsg:
		return l.updateKey(msg)
	}

	newList, cmd := l.list.Update(msg)
	l.list = newList
	return l, cmd
}

// updateKey dispatches key input in the settled order: ctrl+c, then busy-phase
// serialization, then Profile keys, then core defaults, then Bubbles defaults.
func (l *List) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		l.cancel()
		return l, tea.Quit
	}
	if l.phase == phaseIdle {
		if entry, ok := l.actions.ActionFor(msg); ok {
			return l.startAction(entry)
		}
		if key.Matches(msg, l.keys.Refresh) {
			l.phase = phaseRefreshing
			return l, l.refreshCmd()
		}
	} else {
		// Busy phases: q cancels the background child and quits, and duplicate
		// action and refresh input is rejected.
		if msg.String() == "q" {
			l.cancel()
			return l, tea.Quit
		}
		if _, ok := l.actions.ActionFor(msg); ok {
			return l, nil
		}
		if key.Matches(msg, l.keys.Refresh) {
			return l, nil
		}
	}

	newList, cmd := l.list.Update(msg)
	l.list = newList
	return l, cmd
}

// startAction prepares the Action for the selected Row and runs it. External
// Plans run in the background through the Runner in the current Workspace
// directory; Move Plans update the logical Workspace. Preparation failures
// and not-yet-supported operation kinds fail visibly and perform no operation.
func (l *List) startAction(entry keys.Entry) (tea.Model, tea.Cmd) {
	row, selected := l.selectedRow()
	plan, err := action.Prepare(action.Binding{Command: entry.Command, Interactive: entry.Interactive}, row, selected)
	if err != nil {
		l.setActionError(err)
		return l, nil
	}
	if entry.Confirm {
		l.setActionError(errors.New("action confirmation is not supported yet"))
		return l, nil
	}
	if plan.Kind() == action.Move {
		return l.startMove(plan.Target())
	}
	if plan.Interactive() {
		l.setActionError(errors.New("interactive actions are not supported yet"))
		return l, nil
	}
	cmd, err := command.New(plan.Argv()...)
	if err != nil {
		l.setActionError(err)
		return l, nil
	}
	l.phase = phaseRunning
	l.err = nil
	l.actionErr = false
	return l, l.runCmd(cmd.WithDir(l.workspace.Dir()))
}

// startMove runs a Move against the logical Workspace. Success produces
// exactly one refresh in the new directory; failure stays visible with no
// automatic refresh or repeated Move.
func (l *List) startMove(target string) (tea.Model, tea.Cmd) {
	l.phase = phaseRunning
	l.err = nil
	l.actionErr = false
	return l, l.moveCmd(target)
}

// moveCmd resolves the Move target against the current logical Workspace,
// requires an existing directory, and updates state only on success
// (check-then-set). It never changes the process-global directory.
func (l *List) moveCmd(target string) tea.Cmd {
	return func() tea.Msg {
		if err := l.workspace.Move(target); err != nil {
			return ui.ActionErrorMsg{Err: err}
		}
		return ui.ActionSucceededMsg{}
	}
}

func (l *List) selectedRow() (action.Row, bool) {
	item := l.list.SelectedItem()
	if item == nil {
		return "", false
	}
	row, ok := item.(components.Row)
	if !ok {
		return "", false
	}
	return action.Row(string(row)), true
}

func (l *List) setActionError(err error) {
	l.err = err
	l.actionErr = true
}

// runCmd executes one background Action through the Runner. The child
// receives no stdin, successful stdout is discarded, and failures carry
// stderr. Success produces exactly one refresh; failure produces none.
func (l *List) runCmd(cmd command.Cmd) tea.Cmd {
	return func() tea.Msg {
		if err := l.runner.Run(l.ctx, cmd); err != nil {
			return ui.ActionErrorMsg{Err: err}
		}
		return ui.ActionSucceededMsg{}
	}
}

func (l *List) View() string {
	if l.err != nil {
		if l.actionErr {
			return "Action error: " + l.err.Error() + "\n\nPress r to refresh, q to quit."
		}
		return "Error: " + l.err.Error() + "\n\nPress r to retry, q to quit."
	}
	return l.list.View() + "\n" + ui.HelpStyle.Render(l.shortHelpLine())
}

// refreshCmd runs one Registered-command refresh in the current logical
// Workspace directory and returns its result message. The refresh child is
// canceled through the List context.
func (l *List) refreshCmd() tea.Cmd {
	return func() tea.Msg {
		output, err := l.runner.CaptureLines(l.ctx, l.cmd.WithDir(l.workspace.Dir()))
		if err != nil {
			return ui.RefreshErrorMsg{Err: err}
		}

		skip := min(max(l.linesToSkip, 0), len(output))
		rows := make([]list.Item, len(output)-skip)
		for i, line := range output[skip:] {
			rows[i] = components.Row(line)
		}

		return ui.UpdateMsg[[]list.Item]{Value: rows}
	}
}

// Refresh runs one Registered-command refresh and returns its message. It is a
// compatibility wrapper keeping existing refresh callers green.
func (l *List) Refresh() tea.Msg { return l.refreshCmd()() }

// Close cancels in-flight background refreshes and actions. It is idempotent
// and main defers it so quitting terminates background children.
func (l *List) Close() { l.cancel() }
