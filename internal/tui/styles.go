package tui

import "github.com/charmbracelet/lipgloss"

var (
	colorAccent  = lipgloss.Color("#58A6FF")
	colorText    = lipgloss.Color("#E6EDF3")
	colorMuted   = lipgloss.Color("#8B949E")
	colorBorder  = lipgloss.Color("#30363D")
	colorSuccess = lipgloss.Color("#3FB950")
	colorWarning = lipgloss.Color("#D29922")
	colorError   = lipgloss.Color("#F85149")
	colorSelect  = lipgloss.Color("#16324F")

	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorAccent)

	subtitleStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	accentStyle = lipgloss.NewStyle().
			Foreground(colorAccent)

	textStyle = lipgloss.NewStyle().
			Foreground(colorText)

	mutedStyle = lipgloss.NewStyle().
			Foreground(colorMuted)

	errorStyle = lipgloss.NewStyle().
			Foreground(colorError)

	warningStyle = lipgloss.NewStyle().
			Foreground(colorWarning)

	successStyle = lipgloss.NewStyle().
			Foreground(colorSuccess)

	selectedStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorAccent).
			Padding(0, 1)

	normalStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1)

	footerStyle = lipgloss.NewStyle().
			Foreground(colorMuted).
			MarginTop(1)
)

var (
	explorerSelectedStyle = lipgloss.NewStyle().
				Foreground(colorText).
				Background(colorSelect).
				Bold(true)

	explorerHeadingStyle = lipgloss.NewStyle().
				Foreground(colorMuted).
				Bold(true)

	explorerPanelStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(colorBorder).
				Padding(0, 1)

	explorerBarStyle = lipgloss.NewStyle().
				Foreground(colorAccent)

	explorerEmptyBarStyle = lipgloss.NewStyle().
				Foreground(colorBorder)
)
