package models

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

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
	phaseConfirming
	phaseRunning
	phaseHandoff
)

// pendingAction is the frozen selected Row and prepared Plan behind the
// confirmation modal. While confirmation is pending neither can change: the
// List consumes every key except the confirmation matrix and ctrl+c, and
// approval executes exactly this Plan.
type pendingAction struct {
	row  action.Row
	plan action.Plan
}

// Deps are the List's injected dependencies: the Registered command used for
// refreshes, the Profile whose Key bindings dispatch Actions, the Runner that
// executes background work, the Handoff that yields the terminal to
// Interactive actions, and the logical Workspace whose directory refreshes
// and Actions run in. Runner, Handoff, and Workspace are required: callers
// inject them explicitly, as main does.
type Deps struct {
	Cmd         command.Cmd
	Profile     config.Profile
	Runner      command.Runner
	Handoff     ui.Handoff
	LinesToSkip int
	// ShowHeader renders the lines skipped by LinesToSkip as a non-selectable
	// header above the Rows instead of dropping them.
	ShowHeader bool
	Workspace  *workspace.Workspace
}

type List struct {
	list          list.Model
	keys          *keys.ListKeyMap
	actions       keys.Model
	helpWidth     int
	cmd           command.Cmd
	runner        command.Runner
	handoff       ui.Handoff
	workspace     *workspace.Workspace
	linesToSkip   int
	showHeader    bool
	header        []string
	phase         phase
	pending       *pendingAction
	overlay       bool
	overlayScroll int
	err           error
	actionErr     bool
	width         int
	height        int
	ctx           context.Context
	cancel        context.CancelFunc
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

	ctx, cancel := context.WithCancel(context.Background())
	return &List{
		list:        l,
		keys:        &lk,
		actions:     keys.NewModel(deps.Profile, defaults),
		helpWidth:   initialWidth - shortHelpPadding,
		cmd:         deps.Cmd,
		runner:      deps.Runner,
		handoff:     deps.Handoff,
		workspace:   deps.Workspace,
		linesToSkip: deps.LinesToSkip,
		showHeader:  deps.ShowHeader,
		width:       initialWidth,
		height:      initialHeight,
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
	case ui.HandoffDoneMsg:
		// Handoff completion is reported only after terminal restoration and
		// carries the interactive exit result. Success causes exactly one
		// Registered-command refresh in the current Workspace; failure stays
		// visible with no automatic refresh or repetition.
		if msg.Err != nil {
			l.phase = phaseIdle
			l.err = msg.Err
			l.actionErr = true
			return l, nil
		}
		l.phase = phaseRefreshing
		l.err = nil
		l.actionErr = false
		return l, l.refreshCmd()
	case ui.UpdateMsg[[]string]:
		l.phase = phaseIdle
		l.err = nil
		l.actionErr = false
		output := msg.Value
		skip := min(max(l.linesToSkip, 0), len(output))
		// Skipped lines either disappear (default) or render as a header above
		// the Rows; they never become Rows, so $N indexing is unchanged.
		if l.showHeader {
			l.header = output[:skip]
		} else {
			l.header = nil
		}
		rows := make([]list.Item, len(output)-skip)
		for i, line := range output[skip:] {
			rows[i] = components.Row(line)
		}
		l.list.SetHeight(l.listHeight())
		return l, l.list.SetItems(rows)
	case tea.WindowSizeMsg:
		l.helpWidth = max(msg.Width-shortHelpPadding, 0)
		l.width = msg.Width
		l.height = msg.Height
		if l.overlay {
			// The overlay rewraps at render time from the current width;
			// clamp its scroll without touching the underlying List, which
			// is resized on dismissal.
			l.clampOverlayScroll()
			return l, nil
		}
		l.list.SetWidth(msg.Width)
		l.list.SetHeight(l.listHeight())
		return l, nil
	case tea.KeyMsg:
		return l.updateKey(msg)
	}

	newList, cmd := l.list.Update(msg)
	l.list = newList
	return l, cmd
}

// updateKey dispatches key input in the settled order: handoff input
// ownership, then ctrl+c, then the confirmation matrix, then the open Help
// overlay, then busy-phase serialization, then Profile keys, then core
// defaults, then Bubbles defaults.
func (l *List) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if l.phase == phaseHandoff {
		// During handoff the interactive child owns terminal input and its
		// own lifecycle: the List processes no Profile, action, refresh,
		// help, navigation, or quit keys. q and ctrl+c belong to the child
		// terminal session, and List cleanup never cancels the child.
		return l, nil
	}
	if msg.String() == "ctrl+c" {
		l.cancel()
		return l, tea.Quit
	}
	if l.phase == phaseConfirming {
		switch msg.String() {
		case "y", "enter":
			return l.confirmPending()
		case "n", "esc":
			// Cancellation performs no operation or refresh and returns to
			// the unchanged idle List, error state included.
			l.pending = nil
			l.phase = phaseIdle
			return l, nil
		default:
			// q, action, refresh, help, and navigation keys are all ignored
			// while confirmation is pending: the frozen Row and Plan cannot
			// change and no duplicate operation can start.
			return l, nil
		}
	}
	if l.overlay {
		return l.updateOverlayKey(msg)
	}
	if l.phase == phaseIdle {
		if entry, ok := l.actions.ActionFor(msg); ok {
			return l.startAction(entry)
		}
		if key.Matches(msg, l.keys.Refresh) {
			l.phase = phaseRefreshing
			return l, l.refreshCmd()
		}
		if key.Matches(msg, l.keys.Help) {
			// Profile keys had first claim on ?: reaching the core help
			// default means no Profile binding claims it, so the Help
			// overlay opens from idle.
			l.openOverlay()
			return l, nil
		}
	} else {
		// Busy phases: q cancels the background child and quits, and duplicate
		// action, refresh, and help input is rejected.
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
		if key.Matches(msg, l.keys.Help) {
			// ? is ignored during refresh and running.
			return l, nil
		}
	}

	newList, cmd := l.list.Update(msg)
	l.list = newList
	return l, cmd
}

// startAction prepares the Action for the selected Row. A binding with
// confirmation enabled freezes the selected Row and prepared Plan behind the
// centered modal and runs nothing until approval; any other binding executes
// the Plan immediately. Preparation failures fail visibly and perform no
// operation.
func (l *List) startAction(entry keys.Entry) (tea.Model, tea.Cmd) {
	row, selected := l.selectedRow()
	plan, err := action.Prepare(action.Binding{Command: entry.Command, Interactive: entry.Interactive}, row, selected)
	if err != nil {
		l.setActionError(err)
		return l, nil
	}
	if entry.Confirm {
		l.pending = &pendingAction{row: row, plan: plan}
		l.phase = phaseConfirming
		return l, nil
	}
	return l.executePlan(plan)
}

// confirmPending executes the frozen Plan behind the confirmation modal.
func (l *List) confirmPending() (tea.Model, tea.Cmd) {
	if l.pending == nil {
		l.phase = phaseIdle
		return l, nil
	}
	pending := l.pending
	l.pending = nil
	return l.executePlan(pending.plan)
}

// executePlan runs a prepared Plan through the existing execution paths:
// Move Plans update the logical Workspace, external Plans run in the
// background through the Runner in the current Workspace directory, and
// interactive Plans yield the terminal through the Handoff adapter.
// Confirmation composes with these paths without changing their success
// refresh or failure behavior.
func (l *List) executePlan(plan action.Plan) (tea.Model, tea.Cmd) {
	if plan.Kind() == action.Move {
		return l.startMove(plan.Target())
	}
	cmd, err := command.New(plan.Argv()...)
	if err != nil {
		l.phase = phaseIdle
		l.setActionError(err)
		return l, nil
	}
	cmd = cmd.WithDir(l.workspace.Dir())
	if plan.Interactive() {
		return l.startHandoff(cmd)
	}
	l.phase = phaseRunning
	l.err = nil
	l.actionErr = false
	return l, l.runCmd(cmd)
}

// startHandoff yields the terminal to the interactive child through the
// Handoff adapter. During the handoff phase the child owns terminal input
// and its own lifecycle, so List cleanup never cancels it; completion is
// reported as a HandoffDoneMsg only after the terminal is restored.
func (l *List) startHandoff(cmd command.Cmd) (tea.Model, tea.Cmd) {
	l.phase = phaseHandoff
	l.err = nil
	l.actionErr = false
	return l, l.handoff.HandOff(cmd)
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

// errorHeading returns the settled error heading, keeping action failures
// distinct from refresh failures.
func (l *List) errorHeading() string {
	if l.actionErr {
		return "Action error: "
	}
	return "Error: "
}

func (l *List) View() string {
	if l.phase == phaseConfirming && l.pending != nil {
		return l.confirmView()
	}
	if l.overlay {
		return l.overlayView()
	}
	if l.err != nil {
		if l.actionErr {
			// Action failures: r refreshes the rows only and never repeats
			// the failed action.
			return l.errorHeading() + l.err.Error() + "\n\nPress r to refresh rows only (the action is not repeated), q to quit."
		}
		return l.errorHeading() + l.err.Error() + "\n\nPress r to retry, q to quit."
	}
	view := l.list.View() + "\n" + ui.HelpStyle.Render(l.shortHelpLine())
	if len(l.header) > 0 {
		// shortcut: header lines render unwrapped; a header wider than the
		// terminal overflows instead of wrapping, upgrade if that matters.
		view = strings.Join(l.header, "\n") + "\n" + view
	}
	return view
}

// listHeight is the terminal rows left for the List after the optional
// header and the short help line.
func (l *List) listHeight() int {
	return max(l.height-shortHelpHeight-len(l.header), 1)
}

// confirmView renders the centered confirmation modal: the frozen selected
// Row, the frozen Plan's exact operation, and the settled key instructions.
func (l *List) confirmView() string {
	operation := strings.Join(l.pending.plan.Argv(), " ")
	if l.pending.plan.Kind() == action.Move {
		operation = "cd " + l.pending.plan.Target()
	}
	content := fmt.Sprintf("Confirm action\n\nRow: %s\nCommand: %s\n\ny/enter confirm • n/esc cancel • q ignored • ctrl+c quit",
		l.pending.row, operation)
	return lipgloss.Place(l.width, l.height, lipgloss.Center, lipgloss.Center, ui.ConfirmStyle.Render(content))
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

		return ui.UpdateMsg[[]string]{Value: output}
	}
}

// Close cancels in-flight background refreshes and actions. It is idempotent
// and main defers it so quitting terminates background children.
func (l *List) Close() { l.cancel() }
