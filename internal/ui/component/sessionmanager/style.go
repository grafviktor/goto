package sessionmanager

import (
	"charm.land/lipgloss/v2"

	"github.com/grafviktor/goto/internal/ui/theme"
)

type styles struct {
	topRow lipgloss.Style
}

func defaultStyles() styles {
	theme := theme.Get().Styles.SessionManager

	return styles{
		topRow: theme.TopRow,
	}
}
