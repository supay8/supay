package fiscal

// EsSectorMVP distinguishes the nine prioritized fiscal documents from experimental profiles.
func EsSectorMVP(sector int, layout string) bool {
	switch sector {
	case 1, 2, 11, 13, 16, 17, 28, 34:
		return layout == ""
	case 24:
		return layout == string(LayoutNotaCreditoDebito)
	default:
		return false
	}
}
