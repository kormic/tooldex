package tui

import (
	"github.com/charmbracelet/lipgloss"
)

var (
	styleBrand    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	styleSubtitle = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	styleText     = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	styleBold     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("255"))
	styleMuted    = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))
	styleAccent   = lipgloss.NewStyle().Foreground(lipgloss.Color("39"))
	styleAccentB  = lipgloss.NewStyle().Foreground(lipgloss.Color("39")).Bold(true)
	styleGreen    = lipgloss.NewStyle().Foreground(lipgloss.Color("78"))
	styleGreenB   = lipgloss.NewStyle().Foreground(lipgloss.Color("78")).Bold(true)
	styleAmber    = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	styleAmberB   = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true)
	styleRed      = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	styleRedB     = lipgloss.NewStyle().Foreground(lipgloss.Color("203")).Bold(true)
	styleTab      = lipgloss.NewStyle().Padding(0, 1).Foreground(lipgloss.Color("250"))
	styleTabOn    = lipgloss.NewStyle().Padding(0, 1).Bold(true).Foreground(lipgloss.Color("16")).Background(lipgloss.Color("39"))
	styleBox      = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("240")).Padding(0, 1)
	styleTitle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
)
