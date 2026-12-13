package sessionmanager

import (
	"charm.land/lipgloss/v2"

	"github.com/grafviktor/goto/internal/ui/theme"
)

type styles struct {
	topRow        lipgloss.Style
	selectedTitle lipgloss.Style
	title         lipgloss.Style
	footer        lipgloss.Style
	notice        lipgloss.Style
}

func defaultStyles() styles {
	theme := theme.Get().Styles.SessionManager

	return styles{
		topRow:        theme.TopRow,
		selectedTitle: theme.SelectedTitle,
		title:         theme.Title,
		footer:        theme.Footer,
		notice:        theme.Notice,
	}
}
