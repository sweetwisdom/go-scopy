//go:build windows

package windowhost

import (
	"os"
	"testing"
	"time"
	"unsafe"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func TestEdgeTabsStayInWorkArea(t *testing.T) {
	work := rect{-1920, 40, 0, 1040}
	for _, dpi := range []uintptr{96, 144, 192} {
		for _, anchor := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}, {1, 1}} {
			r := edgeTabRect(rect{-2400, 1200, -2164, 1248}, work, anchor[0], anchor[1], dpi)
			if r.left < work.left || r.top < work.top || r.right > work.right || r.bottom > work.bottom {
				t.Fatalf("tab outside work area: %+v", r)
			}
			if min(r.right-r.left, r.bottom-r.top) != scaled(12, dpi) {
				t.Fatalf("wrong tab thickness: %+v", r)
			}
		}
	}
}

func TestNativeIslandAutoHide(t *testing.T) {
	if os.Getenv("GOSCOPY_LIVE_ISLAND") != "1" {
		t.Skip("opt-in native island test")
	}
	err := app.RunApplication(func(a *app.Application) error {
		const title = "Go-Scopy Island AutoHide Test"
		var canvas ui.Canvas
		w, err := a.OpenWindow(app.Config{Title: title, Width: 236, Height: 48, WindowMode: app.WindowFrameless}, &canvas)
		if err != nil {
			return err
		}
		defer w.Close()
		h := New(title)
		h.Dock(true)
		if h.dock == 0 {
			t.Fatal("native island not found")
		}
		var before, tab, after rect
		getRect.Call(h.dock, uintptr(unsafe.Pointer(&before)))
		var cursor point
		cursorPosition.Call(uintptr(unsafe.Pointer(&cursor)))
		setCursor := user.NewProc("SetCursorPos")
		defer setCursor.Call(uintptr(cursor.x), uintptr(cursor.y))
		work := workArea(h.dock)
		setCursor.Call(uintptr(work.left+10), uintptr(work.top+10))
		h.AutoHide(time.Now().Add(2 * time.Second))
		getRect.Call(h.dock, uintptr(unsafe.Pointer(&tab)))
		if !h.Hidden() || tab.right-tab.left != scaled(12, dpiOf(h.dock)) {
			t.Fatalf("native tab failed: %+v, hidden=%v", tab, h.Hidden())
		}
		setCursor.Call(uintptr((tab.left+tab.right)/2), uintptr((tab.top+tab.bottom)/2))
		h.AutoHide(time.Now())
		getRect.Call(h.dock, uintptr(unsafe.Pointer(&after)))
		if h.Hidden() || after != before {
			t.Fatalf("hover did not restore island: %+v -> %+v", before, after)
		}
		h.AutoHide(time.Now().Add(2 * time.Second))
		if h.Hidden() {
			t.Fatal("panel hid while pointer remained at the edge")
		}
		setCursor.Call(uintptr((tab.left+tab.right)/2), uintptr(tab.bottom-2))
		h.AutoHide(time.Now().Add(3 * time.Second))
		if h.Hidden() {
			t.Fatal("panel hid over the lower part of the edge tab")
		}
		h.Dock(false)
		getRect.Call(h.dock, uintptr(unsafe.Pointer(&before)))
		setCursor.Call(uintptr(work.left+10), uintptr(work.top+10))
		h.AutoHide(time.Now().Add(5 * time.Second))
		getRect.Call(h.dock, uintptr(unsafe.Pointer(&tab)))
		if !h.Hidden() {
			t.Fatal("expanded panel did not hide")
		}
		setCursor.Call(uintptr((tab.left+tab.right)/2), uintptr((tab.top+tab.bottom)/2))
		h.AutoHide(time.Now())
		getRect.Call(h.dock, uintptr(unsafe.Pointer(&after)))
		if h.Hidden() || before != after {
			t.Fatal("expanded panel was not restored")
		}
		h.Dock(true)
		// Check native snapping before release, then hiding and revealing at all four edges.
		for _, anchor := range [][2]int{{0, -1}, {-1, 0}, {0, 1}, {1, 0}} {
			var start rect
			getRect.Call(h.dock, uintptr(unsafe.Pointer(&start)))
			width, height := start.right-start.left, start.bottom-start.top
			px, py := scaled(65, dpiOf(h.dock)), scaled(24, dpiOf(h.dock))
			setCursor.Call(uintptr(start.left+px), uintptr(start.top+py))
			h.BeginDrag()
			x, y := work.left+(work.right-work.left-width)/2, work.top+(work.bottom-work.top-height)/2
			if anchor[0] < 0 {
				x = work.left + 20
			}
			if anchor[0] > 0 {
				x = work.right - width - 20
			}
			if anchor[1] < 0 {
				y = work.top + 20
			}
			if anchor[1] > 0 {
				y = work.bottom - height - 20
			}
			setCursor.Call(uintptr(x+px), uintptr(y+py))
			h.MoveDrag()
			if h.anchorX != anchor[0] || h.anchorY != anchor[1] {
				t.Fatalf("did not snap during drag: got %d,%d want %v", h.anchorX, h.anchorY, anchor)
			}
			getRect.Call(h.dock, uintptr(unsafe.Pointer(&after)))
			if (anchor[1] < 0 && after.top != work.top) || (anchor[1] > 0 && after.bottom != work.bottom) || (anchor[0] < 0 && after.left != work.left) || (anchor[0] > 0 && after.right != work.right) {
				t.Fatalf("native window not flush with edge: %+v", after)
			}
			h.EndDrag()
			setCursor.Call(uintptr(work.left+10), uintptr(work.top+100))
			h.AutoHide(time.Now().Add(2 * time.Second))
			getRect.Call(h.dock, uintptr(unsafe.Pointer(&tab)))
			if !h.Hidden() {
				t.Fatalf("edge %v did not hide", anchor)
			}
			if (anchor[1] != 0) != (tab.right-tab.left > tab.bottom-tab.top) {
				t.Fatalf("wrong tab orientation at %v: %+v", anchor, tab)
			}
			setCursor.Call(uintptr((tab.left+tab.right)/2), uintptr((tab.top+tab.bottom)/2))
			h.AutoHide(time.Now())
			if h.Hidden() {
				t.Fatalf("edge %v did not restore", anchor)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestIslandSnapsWithinMonitorWorkArea(t *testing.T) {
	for _, tc := range []struct {
		name               string
		window, work, want rect
		ax, ay             int
	}{
		{"top", rect{600, 15, 836, 63}, rect{0, 0, 1920, 1040}, rect{600, 12, 836, 60}, 0, -1},
		{"bottom-right", rect{1674, 982, 1910, 1030}, rect{0, 0, 1920, 1040}, rect{1674, 980, 1910, 1028}, 0, 1},
		{"free", rect{500, 400, 736, 448}, rect{0, 0, 1920, 1040}, rect{500, 400, 736, 448}, 0, 0},
		{"negative-monitor", rect{-1930, 300, -1694, 348}, rect{-1920, 0, 0, 1040}, rect{-1908, 300, -1672, 348}, -1, 0},
		{"taskbar", rect{500, 1100, 844, 1372}, rect{0, 40, 1920, 1040}, rect{500, 756, 844, 1028}, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ax, ay := snapRect(tc.window, tc.work, 24, 12)
			if got != tc.want || ax != tc.ax || ay != tc.ay {
				t.Fatalf("got %+v (%d, %d), want %+v (%d, %d)", got, ax, ay, tc.want, tc.ax, tc.ay)
			}
		})
	}
}

func TestDragSnapThresholdAndDetachment(t *testing.T) {
	work := rect{-1920, 40, 0, 1040}
	for _, tc := range []struct {
		name             string
		r                rect
		ax, ay, wax, way int
	}{
		{"top-magnet", rect{-1200, 75, -964, 123}, 0, 0, 0, -1},
		{"top-hold", rect{-1200, 100, -964, 148}, 0, -1, 0, -1},
		{"top-detach", rect{-1200, 105, -964, 153}, 0, -1, 0, 0},
		{"top-corner", rect{-1920, 40, -1684, 88}, 0, 0, 0, -1},
		{"left-magnet", rect{-1885, 400, -1649, 448}, 0, 0, -1, 0},
		{"right-magnet", rect{-271, 400, -35, 448}, 0, 0, 1, 0},
		{"bottom-magnet", rect{-1200, 957, -964, 1005}, 0, 0, 0, 1},
		{"free", rect{-1200, 400, -964, 448}, 1, 0, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, ax, ay := snapDragRect(tc.r, work, 40, 64, tc.ax, tc.ay)
			if ax != tc.wax || ay != tc.way {
				t.Fatalf("got %+v anchors %d,%d, want %d,%d", r, ax, ay, tc.wax, tc.way)
			}
		})
	}
}
