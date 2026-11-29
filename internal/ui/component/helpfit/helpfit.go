// Package helpfit keeps the short help of a list on a single row.
package helpfit

import (
	"charm.land/bubbles/v2/help"
	"charm.land/lipgloss/v2"
)

// Fit sets the maximum width of the help model, so the short help is never longer than
// maxWidth and is rendered on one row.
func Fit(h *help.Model, keys help.KeyMap, maxWidth int) {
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
