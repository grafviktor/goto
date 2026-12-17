// Package utils provides shared UI component helpers.
package utils

import (
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/lipgloss/v2"
)

// FixHelpModelWidth sets the maximum width of the help model, so the short help is never longer than
// maxWidth and is rendered on one row.
func FixHelpModelWidth(h *help.Model, keys help.KeyMap, maxWidth int) {
	maxWidth = max(maxWidth, 1)
	h.SetWidth(maxWidth)

	if h.ShowAll {
		return
	}

	for w := maxWidth; w > 1; w-- {
		h.SetWidth(w)
		if lipgloss.Width(h.View(keys)) <= maxWidth {
			return
		}
	}
}

// FixListTitleStyleBug replaces the ANSI reset and leading spaces with styled spaces.
// bubbles/list.titleView() appends "  " + statusMessage right after the title's ANSI reset
// sequence, so those spaces lose the title bar background. Replace the reset and the two
// spaces with background-styled spaces.
func FixListTitleStyleBug(view string, titleStyle lipgloss.Style) string {
	titleBarLine, rest, hasRest := strings.Cut(view, "\n")
	if !hasRest {
		return view
	}

	styledSpaces := titleStyle.UnsetPadding().Render("  ")
	titleBarLine = strings.Replace(titleBarLine, "\x1b[m  ", styledSpaces, 1)
	titleBarLine = strings.Replace(titleBarLine, "\x1b[0m  ", styledSpaces, 1)

	return titleBarLine + "\n" + rest
}
