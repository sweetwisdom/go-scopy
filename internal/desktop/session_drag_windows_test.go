//go:build windows

package desktop

import (
	"context"
	"fmt"
	"os"
	"syscall"
	"testing"
	"unsafe"

	"github.com/go-scopy/go-scopy/internal/windowhost"
	"github.com/vivaui/viva/app"
)

// Exercise the real Viva pointer routing and title hit area as well as HWND geometry.
func TestNativeIslandTitleDrag(t *testing.T) {
	if os.Getenv("GOSCOPY_LIVE_ISLAND") != "1" {
		t.Skip("opt-in native island drag test")
	}
	user := syscall.NewLazyDLL("user32.dll")
	findWindow := user.NewProc("FindWindowW")
	send := user.NewProc("SendMessageW")
	setCursor := user.NewProc("SetCursorPos")
	getRect := user.NewProc("GetWindowRect")
	type nativeRect struct{ left, top, right, bottom int32 }
	type nativePoint struct{ x, y int32 }
	var original nativePoint
	user.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&original)))
	defer setCursor.Call(uintptr(original.x), uintptr(original.y))
	err := app.RunApplication(func(a *app.Application) error {
		const title = "Go-Scopy Title Drag Integration"
		u := New(sample())
		u.SetApplication(a)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		s := &sessionWindow{owner: u, name: "Drag Test", ctx: ctx, cancel: cancel, collapsed: true, ready: true, native: windowhost.New(title)}
		s.scope = s.tree.Feature("session")
		if err := s.openDock(title); err != nil {
			return err
		}
		defer s.window.Close()
		defer s.dispose()
		titleW, _ := syscall.UTF16PtrFromString(title)
		hwnd, _, _ := findWindow.Call(0, uintptr(unsafe.Pointer(titleW)))
		if hwnd == 0 {
			return fmt.Errorf("island HWND not found")
		}
		m, _, _ := user.NewProc("MonitorFromWindow").Call(hwnd, 2)
		d := struct {
			size          uint32
			monitor, work nativeRect
			flags         uint32
		}{}
		d.size = uint32(unsafe.Sizeof(d))
		user.NewProc("GetMonitorInfoW").Call(m, uintptr(unsafe.Pointer(&d)))
		dpi, _, _ := user.NewProc("GetDpiForWindow").Call(hwnd)
		px, py := int32(90*dpi/96), int32(24*dpi/96)
		for _, edge := range []string{"top", "left", "bottom", "right"} {
			var r nativeRect
			getRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
			w, h := r.right-r.left, r.bottom-r.top
			setCursor.Call(uintptr(r.left+px), uintptr(r.top+py))
			send.Call(hwnd, 0x0201, 1, uintptr(uint32(uint16(px))|uint32(uint16(py))<<16))
			if !s.dragging {
				return fmt.Errorf("title press did not begin drag")
			}
			x, y := d.work.left+(d.work.right-d.work.left-w)/2, d.work.top+(d.work.bottom-d.work.top-h)/2
			switch edge {
			case "top":
				y = d.work.top + 15
			case "bottom":
				y = d.work.bottom - h - 15
			case "left":
				x = d.work.left + 15
			case "right":
				x = d.work.right - w - 15
			}
			setCursor.Call(uintptr(x+px), uintptr(y+py))
			// Move events use the physical cursor in Host; capture keeps routing to the title.
			send.Call(hwnd, 0x0200, 1, uintptr(uint32(uint16(px))|uint32(uint16(py))<<16))
			getRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
			switch edge {
			case "top":
				if r.top != d.work.top {
					return fmt.Errorf("top did not snap: %+v", r)
				}
			case "bottom":
				if r.bottom != d.work.bottom {
					return fmt.Errorf("bottom did not snap: %+v", r)
				}
			case "left":
				if r.left != d.work.left {
					return fmt.Errorf("left did not snap: %+v", r)
				}
			case "right":
				if r.right != d.work.right {
					return fmt.Errorf("right did not snap: %+v", r)
				}
			}
			send.Call(hwnd, 0x0202, 0, uintptr(uint32(uint16(px))|uint32(uint16(py))<<16))
			if s.dragging {
				return fmt.Errorf("release did not end drag")
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
