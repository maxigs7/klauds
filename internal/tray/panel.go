package tray

const (
	minPanelHeight = 80
	// panelMargin is kept free between the panel and the edges of the work area, its gap to the tray included.
	panelMargin = 24
)

// MaxPanelHeight is the tallest the panel gets on a screen whose work area is workArea high; 0 (unknown) is no limit.
func MaxPanelHeight(workArea int) int {
	if workArea <= 0 {
		return 0
	}

	return max(workArea-panelMargin, minPanelHeight)
}

// PanelHeight is the height of a panel whose content is content high, within limit (0 for none).
func PanelHeight(content, limit int) int {
	if limit > 0 {
		content = min(content, limit)
	}

	return max(content, minPanelHeight)
}
