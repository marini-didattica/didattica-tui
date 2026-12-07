package app

import "github.com/charmbracelet/x/ansi"

// plainContent renders the app without ANSI escapes, for content assertions.
func (m Model) plainContent() string {
	return ansi.Strip(m.renderContent())
}
