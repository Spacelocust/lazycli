package main

// import (
// 	"fmt"
// 	"os"

// 	"github.com/charmbracelet/bubbles/help"
// 	"github.com/charmbracelet/bubbles/key"
// 	tea "github.com/charmbracelet/bubbletea"
// )

// type model struct {
// 	keys keyMap
// 	help help.Model
// }

// func initialModel() model {
// 	return model{
// 		keys: keys,
// 		help: help.New(),
// 	}
// }

// func (m model) Init() tea.Cmd {
// 	return nil
// }

// func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
// 	switch msg := msg.(type) {
// 	case tea.KeyMsg:
// 		switch {
// 		case key.Matches(msg, m.keys.Quit):
// 			return m, tea.Quit
// 		case key.Matches(msg, m.keys.Help):
// 			m.help.ShowAll = !m.help.ShowAll
// 		case key.Matches(msg, m.keys.Refresh):
// 			return m, tea.Println("Refreshing data...")
// 		case key.Matches(msg, m.keys.Save):
// 			return m, tea.Println("Saving file...")
// 		}
// 	case tea.WindowSizeMsg:
// 		m.help.Width = msg.Width
// 	}
// 	return m, nil
// }

// func (m model) View() string {
// 	helpView := m.help.View(m.keys)
// 	return fmt.Sprintf(
// 		"\nBubble Tea Help Demo\n\n"+
// 			"Try pressing the keys to see them in action!\n"+
// 			"Press ? to toggle full help.\n\n"+
// 			"%s\n",
// 		helpView,
// 	)
// }

// func show(items []string) {
// 	p := tea.NewProgram(initialModel(), tea.WithAltScreen())
// 	if _, err := p.Run(); err != nil {
// 		fmt.Printf("Error: %v", err)
// 		os.Exit(1)
// 	}
// }
