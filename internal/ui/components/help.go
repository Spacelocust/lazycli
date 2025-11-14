package components

import (
	"github.com/charmbracelet/bubbles/help"
)

func NewHelp() help.Model {
	h := help.New()
	return h
}
