package hostlist

import (
	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/list"
	"charm.land/lipgloss/v2"

	"github.com/grafviktor/goto/internal/ui/theme"
)

type styles struct {
	list         list.Styles
	help         help.Styles
	listDelegate list.DefaultItemStyles
	listExtra    theme.ListExtraStyles

	// Filter styles.
	prompt      lipgloss.Style
	filterInput lipgloss.Style

	// Paginator styles.
	paginatorActiveDot   string
	paginatorInactiveDot string

	// Group hint - where we display a host group abbreviation in host list title.
	groupAbbreviation lipgloss.Style

	// Status empty - where we display a host group, if it was changed.
	groupHint lipgloss.Style

	// Margins for the whole UI component.
	componentMargins lipgloss.Style
	// Margins used when the list is shown beside an SSH session.
	sessionSidebarMargins lipgloss.Style

	// footer draws a border above the key shortcuts.
	footer lipgloss.Style
}

func defaultStyles() styles {
	themeSettings := theme.Get().Styles

	return styles{
		sessionSidebarMargins: lipgloss.NewStyle().Margin(0, 1, 0, 0),
		filterInput:           themeSettings.ListExtra.FilterInput,
		groupAbbreviation:     themeSettings.ListExtra.GroupAbbreviation,
		groupHint:             themeSettings.ListExtra.GroupHint,
		help:                  themeSettings.ListHelp,
		list:                  themeSettings.List,
		listDelegate:          themeSettings.ListDelegate,
		listExtra:             themeSettings.ListExtra,
		paginatorActiveDot:    themeSettings.ListExtra.PaginatorActiveDot,
		paginatorInactiveDot:  themeSettings.ListExtra.PaginatorInactiveDot,
		prompt:                themeSettings.ListExtra.Prompt,
		footer:                themeSettings.ListExtra.Footer,
	}
}
