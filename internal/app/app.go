package app

import "github.com/Spacelocust/lazycli/config"

// App holds the core application logic
type App struct {
	config *config.Config
	state  *State
}

func NewApp(cfg *config.Config) *App {
	return &App{
		config: cfg,
		state:  NewState(),
	}
}

// Business logic methods
func (a *App) FetchItems() ([]string, error) {
	// API calls, database queries, etc.
	return []string{"Item 1", "Item 2"}, nil
}

func (a *App) ProcessItem(item string) error {
	// Process item logic
	return nil
}
