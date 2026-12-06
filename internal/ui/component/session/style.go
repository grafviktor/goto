package session

import (
	"charm.land/lipgloss/v2"

	"github.com/grafviktor/goto/internal/ui/theme"
)

type styles struct {
	footer lipgloss.Style
}

func defaultStyles() styles {
	theme := theme.Get().Styles.Session

	return styles{
		footer: theme.Footer,
	}
}
