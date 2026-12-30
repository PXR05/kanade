package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

func RenderBitPerfectConfirmDialog(theme Theme, acceptSelected bool, width, height int) string {
	boxW := clampInt(width-6, 36, 64)
	if width-4 < boxW {
		boxW = max(width-4, 24)
	}
	innerW := max(boxW-6, 18)

	title := lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorWarning)).
		Bold(true).
		Width(innerW).
		Align(lipgloss.Center).
		Render("⚠  Enable Bit-Perfect Mode?")

	warnStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorText)).
		Width(innerW)

	warnings := []string{
		"• Exclusive device access: other apps and system audio may be silenced.",
		"• Bypasses software mixer: hardware/DAC volume may start very loud.",
		"• Check your volume before playing to protect your hearing and gear.",
		"• Format or sample-rate switches may pause playback or fail on unsupported DACs.",
	}

	var lines []string
	lines = append(lines, title, "")
	for _, w := range warnings {
		lines = append(lines, warnStyle.Render(w))
	}

	activeConfirm := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#111111")).
		Background(lipgloss.Color(ColorWarning)).
		Bold(true).
		Padding(0, 2)
	activeCancel := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#111111")).
		Background(lipgloss.Color(theme.Accent)).
		Bold(true).
		Padding(0, 2)
	inactiveBtn := lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorSecondary)).
		Background(lipgloss.Color(ColorHighlight)).
		Padding(0, 2)

	enableBtn := inactiveBtn.Render("Enable Bit-Perfect")
	cancelBtn := activeCancel.Render("Cancel")
	if acceptSelected {
		enableBtn = activeConfirm.Render("Enable Bit-Perfect")
		cancelBtn = inactiveBtn.Render("Cancel")
	}

	buttons := lipgloss.NewStyle().
		Width(innerW).
		Align(lipgloss.Center).
		Render(enableBtn + "   " + cancelBtn)

	hint := lipgloss.NewStyle().
		Foreground(lipgloss.Color(ColorMuted)).
		Width(innerW).
		Align(lipgloss.Center).
		Render("←/→ select · Enter confirm · y enable · Esc cancel")

	lines = append(lines, "", buttons, "", hint)

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(ColorWarning)).
		Padding(1, 2).
		Width(boxW).
		Render(strings.Join(lines, "\n"))

	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}
