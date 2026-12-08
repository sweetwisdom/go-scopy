package desktop

import "github.com/vivaui/viva/ui"

// A quiet handle replaces the full toolbar at the edge. Orientation follows
// the edge; the small indicator shares the island's connection/recording state.
func (s *sessionWindow) paintEdgeTab(canvas *ui.Canvas, size ui.Size) {
	bounds := ui.Rect{X: 1, Y: 1, Width: size.Width - 2, Height: size.Height - 2}
	canvas.RoundedBorder(bounds, 6, 1, ui.RGB(69, 77, 89), ui.RGB(19, 23, 30))
	status := ui.RGB(115, 172, 207)
	if !s.ready {
		status = ui.RGB(219, 176, 94)
	}
	if s.recording && s.ready {
		status = ui.RGB(246, 104, 111)
	}
	if s.closing {
		status = ui.RGB(125, 133, 145)
	}
	canvas.Rounded(ui.Rect{X: size.Width/2 - 2, Y: size.Height/2 - 2, Width: 4, Height: 4}, 2, status)
	canvas.HitWithOptions(s.tree.ID(s.scope, "edge-tab"), ui.Rect{Width: size.Width, Height: size.Height}, "显示灵动岛", ui.HitOptions{Role: ui.RoleButton, Cursor: ui.PointerCursorHand, Hint: "移入显示，拖动标题可移动位置"})
}
