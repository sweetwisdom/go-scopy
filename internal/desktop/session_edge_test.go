package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
)

func TestEdgeHandleAppearance(t *testing.T) {
	for _, tc := range []struct {
		name   string
		w, h   int
		record bool
	}{
		{"horizontal", 64, 12, false}, {"vertical", 12, 64, false}, {"recording", 64, 12, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &sessionWindow{ready: true, recording: tc.record}
			s.scope = s.tree.Feature("edge")
			view, err := headless.Open(app.Config{Width: tc.w, Height: tc.h, Tree: &s.tree, Paint: s.paintEdgeTab}, nil, headless.Options{Scale: 3})
			if err != nil {
				t.Fatal(err)
			}
			defer view.Close()
			if _, ok := view.Hit("显示灵动岛"); !ok {
				t.Fatal("handle missing hover target")
			}
			if dir := os.Getenv("GOSCOPY_ISLAND_PREVIEW"); dir != "" {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
				if err := view.Screenshot(filepath.Join(dir, "edge-"+tc.name+".png")); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
