//go:build windows

// Package windowhost manages scrcpy's native window and its independent controls.
package windowhost

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const Supported = true

var (
	user           = syscall.NewLazyDLL("user32.dll")
	enumerate      = user.NewProc("EnumWindows")
	getPID         = user.NewProc("GetWindowThreadProcessId")
	getText        = user.NewProc("GetWindowTextW")
	isVisible      = user.NewProc("IsWindowVisible")
	getStyle       = user.NewProc("GetWindowLongPtrW")
	setStyle       = user.NewProc("SetWindowLongPtrW")
	getRect        = user.NewProc("GetWindowRect")
	getDPI         = user.NewProc("GetDpiForWindow")
	position       = user.NewProc("SetWindowPos")
	cursorPosition = user.NewProc("GetCursorPos")
	monitorWindow  = user.NewProc("MonitorFromWindow")
	monitorInfo    = user.NewProc("GetMonitorInfoW")
	setRegion      = user.NewProc("SetWindowRgn")
	foreground     = user.NewProc("SetForegroundWindow")
	showWindow     = user.NewProc("ShowWindow")
	isIconic       = user.NewProc("IsIconic")
	keybdEvent     = user.NewProc("keybd_event")
	asyncKeyState  = user.NewProc("GetAsyncKeyState")
	gdi            = syscall.NewLazyDLL("gdi32.dll")
	roundRegion    = gdi.NewProc("CreateRoundRectRgn")
	deleteObject   = gdi.NewProc("DeleteObject")
	findMu         sync.Mutex
	findNext       atomic.Uint64
	findRequests   = map[uintptr]*findRequest{}
	findCallback   = syscall.NewCallback(func(hwnd, data uintptr) uintptr {
		findMu.Lock()
		r := findRequests[data]
		findMu.Unlock()
		if r == nil {
			return 0
		}
		var pid uint32
		getPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
		if pid != r.pid {
			return 1
		}
		if r.title != "" {
			var title [512]uint16
			getText.Call(hwnd, uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
			if syscall.UTF16ToString(title[:]) != r.title {
				return 1
			}
		} else if visible, _, _ := isVisible.Call(hwnd); visible == 0 {
			return 1
		}
		r.hwnd = hwnd
		return 0
	})
)

type findRequest struct {
	pid   uint32
	title string
	hwnd  uintptr
}
type rect struct{ left, top, right, bottom int32 }
type point struct{ x, y int32 }
type monitorDetails struct {
	size          uint32
	monitor, work rect
	flags         uint32
}

// Host observes the scrcpy process without parenting or changing its window.
// Control-window methods run on Viva's UI thread; Attach runs on a worker.
type Host struct {
	mu                sync.Mutex
	title             string
	target            uintptr
	dock              uintptr
	collapsed, placed bool
	anchorX, anchorY  int
	regionW, regionH  int32
	regionDPI         uintptr
	dragStart         point
	dragRect          rect
	dragging, moved   bool
	hidden            bool
	shownRect         rect
	lastInside        time.Time
}

func New(title string) *Host { return &Host{title: title} }

func find(pid uint32, title string) uintptr {
	r := findRequest{pid: pid, title: title}
	id := uintptr(findNext.Add(1))
	findMu.Lock()
	findRequests[id] = &r
	findMu.Unlock()
	enumerate.Call(findCallback, id)
	findMu.Lock()
	delete(findRequests, id)
	findMu.Unlock()
	return r.hwnd
}

func (h *Host) Attach(ctx context.Context, pid int) error {
	timer := time.NewTicker(50 * time.Millisecond)
	defer timer.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if hwnd := find(uint32(pid), ""); hwnd != 0 {
			h.mu.Lock()
			h.target = hwnd
			h.mu.Unlock()
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func workArea(hwnd uintptr) rect {
	m, _, _ := monitorWindow.Call(hwnd, 2)
	d := monitorDetails{size: uint32(unsafe.Sizeof(monitorDetails{}))}
	if ok, _, _ := monitorInfo.Call(m, uintptr(unsafe.Pointer(&d))); ok != 0 {
		return d.work
	}
	return rect{0, 0, 1920, 1080}
}

func dpiOf(hwnd uintptr) uintptr {
	dpi, _, _ := getDPI.Call(hwnd)
	if dpi == 0 {
		return 96
	}
	return dpi
}
func scaled(value int32, dpi uintptr) int32 { return int32((int64(value)*int64(dpi) + 48) / 96) }

// Dock sizes an independent, topmost island. Expanding preserves its screen edge.
func (h *Host) Dock(collapsed bool) {
	if h.dock == 0 {
		h.dock = find(uint32(os.Getpid()), h.title)
		if h.dock == 0 {
			return
		}
		style, _, _ := getStyle.Call(h.dock, ^uintptr(15))
		setStyle.Call(h.dock, ^uintptr(15), style&^uintptr(0x00CF0000))
		ex, _, _ := getStyle.Call(h.dock, ^uintptr(19))
		setStyle.Call(h.dock, ^uintptr(19), (ex&^uintptr(0x40000))|0x80)
	}
	if h.placed && h.collapsed == collapsed {
		h.RefreshDock()
		return
	}
	h.reveal()
	dpi := dpiOf(h.dock)
	w, height := int32(236), int32(48)
	if !collapsed {
		w, height = 344, 440
	}
	w, height = scaled(w, dpi), scaled(height, dpi)
	var current rect
	getRect.Call(h.dock, uintptr(unsafe.Pointer(&current)))
	work := workArea(h.dock)
	gap := int32(0)
	x, y := (current.left+current.right-w)/2, current.top
	if !h.placed {
		h.anchorX = 1
		y = work.top + (work.bottom-work.top-height)/2
		h.lastInside = time.Now()
	}
	if h.anchorX == -1 {
		x = work.left + gap
	}
	if h.anchorX == 1 {
		x = work.right - gap - w
	}
	if h.anchorY == -1 {
		y = work.top + gap
	}
	if h.anchorY == 1 {
		y = work.bottom - gap - height
	}
	x = max(work.left, min(x, work.right-w))
	y = max(work.top, min(y, work.bottom-height))
	h.collapsed, h.placed = collapsed, true
	// HWND_TOPMOST, no activation, frame changed. No owner ties it to the phone.
	position.Call(h.dock, ^uintptr(0), uintptr(x), uintptr(y), uintptr(w), uintptr(height), 0x0030)
	h.RefreshDock()
}

// RefreshDock also handles DPI changes while crossing monitors.
func (h *Host) RefreshDock() {
	if h.dock == 0 {
		return
	}
	var r rect
	getRect.Call(h.dock, uintptr(unsafe.Pointer(&r)))
	w, height, dpi := r.right-r.left, r.bottom-r.top, dpiOf(h.dock)
	if w == h.regionW && height == h.regionH && dpi == h.regionDPI {
		return
	}
	radius := scaled(28, dpi)
	if h.collapsed || h.hidden {
		radius = min(w, height) / 2
	}
	// HRGN has binary coverage. Keep its coarse hit-test shape outside the
	// painted curve so it cannot cut off DirectComposition's alpha fringe.
	radius = max(radius-scaled(3, dpi), 1)
	region, _, _ := roundRegion.Call(0, 0, uintptr(w+1), uintptr(height+1), uintptr(radius*2), uintptr(radius*2))
	if region == 0 {
		return
	}
	if ok, _, _ := setRegion.Call(h.dock, region, 1); ok == 0 {
		deleteObject.Call(region)
		return
	}
	h.regionW, h.regionH, h.regionDPI = w, height, dpi
}

func (h *Host) BeginDrag() {
	if h.dock == 0 {
		return
	}
	h.reveal()
	cursorPosition.Call(uintptr(unsafe.Pointer(&h.dragStart)))
	getRect.Call(h.dock, uintptr(unsafe.Pointer(&h.dragRect)))
	h.dragging, h.moved = true, false
}
func (h *Host) MoveDrag() {
	if !h.dragging {
		return
	}
	var cursor point
	cursorPosition.Call(uintptr(unsafe.Pointer(&cursor)))
	dx, dy := cursor.x-h.dragStart.x, cursor.y-h.dragStart.y
	threshold := scaled(4, dpiOf(h.dock))
	if !h.moved && abs32(dx) < threshold && abs32(dy) < threshold {
		return
	}
	h.moved = true
	r := rect{h.dragRect.left + dx, h.dragRect.top + dy, h.dragRect.right + dx, h.dragRect.bottom + dy}
	// Select the monitor at the pointer, even before the window has crossed it.
	work := workAreaAt(cursor, h.dock)
	dpi := dpiOf(h.dock)
	r, h.anchorX, h.anchorY = snapDragRect(r, work, scaled(40, dpi), scaled(64, dpi), h.anchorX, h.anchorY)
	position.Call(h.dock, 0, uintptr(r.left), uintptr(r.top), 0, 0, 0x0015)
}
func (h *Host) EndDrag() {
	if !h.dragging {
		return
	}
	h.MoveDrag()
	h.dragging = false
	h.lastInside = time.Now()
	if !h.moved {
		return
	}
	var r rect
	getRect.Call(h.dock, uintptr(unsafe.Pointer(&r)))
	dpi := dpiOf(h.dock)
	r, h.anchorX, h.anchorY = snapRect(r, workArea(h.dock), scaled(40, dpi), 0)
	position.Call(h.dock, 0, uintptr(r.left), uintptr(r.top), 0, 0, 0x0015)
	h.RefreshDock()
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}
func snapRect(r, work rect, threshold, gap int32) (rect, int, int) {
	w, height := r.right-r.left, r.bottom-r.top
	x := max(work.left, min(r.left, work.right-w))
	y := max(work.top, min(r.top, work.bottom-height))
	ax, ay := 0, 0
	// Select one nearest edge. At corners top/bottom win ties, so the tab's
	// orientation never depends on an unrelated horizontal anchor.
	distance := threshold + 1
	for _, edge := range []struct {
		d      int32
		ax, ay int
	}{
		{abs32(y - work.top), 0, -1}, {abs32(work.bottom - y - height), 0, 1},
		{abs32(x - work.left), -1, 0}, {abs32(work.right - x - w), 1, 0},
	} {
		if edge.d < distance {
			distance, ax, ay = edge.d, edge.ax, edge.ay
		}
	}
	if ax < 0 {
		x = work.left + gap
	}
	if ax > 0 {
		x = work.right - w - gap
	}
	if ay < 0 {
		y = work.top + gap
	}
	if ay > 0 {
		y = work.bottom - height - gap
	}
	return rect{x, y, x + w, y + height}, ax, ay
}

func snapDragRect(r, work rect, threshold, release int32, ax, ay int) (rect, int, int) {
	w, height := r.right-r.left, r.bottom-r.top
	// Hysteresis lets the user slide along an edge without chatter, and pull
	// away deliberately. All calculations use the original drag offset.
	switch {
	case ay < 0 && r.top <= work.top+release:
		r.top, r.bottom = work.top, work.top+height
	case ay > 0 && r.bottom >= work.bottom-release:
		r.top, r.bottom = work.bottom-height, work.bottom
	case ax < 0 && r.left <= work.left+release:
		r.left, r.right = work.left, work.left+w
	case ax > 0 && r.right >= work.right-release:
		r.left, r.right = work.right-w, work.right
	default:
		return snapRect(r, work, threshold, 0)
	}
	x := max(work.left, min(r.left, work.right-w))
	y := max(work.top, min(r.top, work.bottom-height))
	return rect{x, y, x + w, y + height}, ax, ay
}

func workAreaAt(cursor point, fallback uintptr) rect {
	// MonitorFromRect avoids packing a POINT into architecture-specific ABI arguments.
	r := rect{cursor.x, cursor.y, cursor.x + 1, cursor.y + 1}
	m, _, _ := user.NewProc("MonitorFromRect").Call(uintptr(unsafe.Pointer(&r)), 2)
	d := monitorDetails{size: uint32(unsafe.Sizeof(monitorDetails{}))}
	if ok, _, _ := monitorInfo.Call(m, uintptr(unsafe.Pointer(&d))); ok != 0 {
		return d.work
	}
	return workArea(fallback)
}

func (h *Host) Focus() {
	h.mu.Lock()
	target := h.target
	h.mu.Unlock()
	if target == 0 {
		return
	}
	if minimized, _, _ := isIconic.Call(target); minimized != 0 {
		showWindow.Call(target, 9)
	}
	foreground.Call(target)
}

// ScreenOff drives scrcpy's own screen shortcut (MOD+o / MOD+Shift+o) with
// synthesized keystrokes, so the phone's panel turns off while mirroring
// keeps running and the device stays interactive. true turns the screen off.
func (h *Host) ScreenOff(off bool) error {
	h.mu.Lock()
	target := h.target
	h.mu.Unlock()
	if target == 0 {
		return errors.New("投屏窗口未就绪")
	}
	if minimized, _, _ := isIconic.Call(target); minimized != 0 {
		showWindow.Call(target, 9)
	}
	foreground.Call(target)
	const (
		vkMenu  = 0x12
		vkShift = 0x10
		keyO    = 0x4F
		keyUp   = 0x0002
	)
	keyEvent := func(key uintptr, up bool) {
		flags := uintptr(0)
		if up {
			flags = keyUp
		}
		keybdEvent.Call(key, 0, flags, 0)
	}
	keyEvent(vkMenu, false)
	if !off {
		keyEvent(vkShift, false)
	}
	keyEvent(keyO, false)
	keyEvent(keyO, true)
	if !off {
		keyEvent(vkShift, true)
	}
	keyEvent(vkMenu, true)
	return nil
}
func (h *Host) Release() {
	h.mu.Lock()
	h.target = 0
	h.mu.Unlock()
	h.dock, h.dragging = 0, false
}

func (h *Host) Hidden() bool { return h.hidden }

// AutoHide is polled on the UI thread, including while only the edge tab is visible.
func (h *Host) AutoHide(now time.Time) {
	if h.dock == 0 || h.dragging {
		return
	}
	var r rect
	if ok, _, _ := getRect.Call(h.dock, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return
	}
	var cursor point
	if ok, _, _ := cursorPosition.Call(uintptr(unsafe.Pointer(&cursor))); ok == 0 {
		return
	}
	hover := r
	if !h.hidden {
		// Keep the revealed panel open while the pointer crosses the small gap
		// between the screen edge and the controls.
		work := workArea(h.dock)
		if h.anchorX < 0 {
			hover.left = work.left
		}
		if h.anchorX > 0 {
			hover.right = work.right
		}
		if h.anchorY < 0 {
			hover.top = work.top
		}
		if h.anchorY > 0 {
			hover.bottom = work.bottom
		}
	}
	inside := cursor.x >= hover.left && cursor.x < hover.right && cursor.y >= hover.top && cursor.y < hover.bottom
	if !h.hidden && (h.anchorX != 0 || h.anchorY != 0) {
		tab := edgeTabRect(r, workArea(h.dock), h.anchorX, h.anchorY, dpiOf(h.dock))
		inside = inside || (cursor.x >= tab.left && cursor.x < tab.right && cursor.y >= tab.top && cursor.y < tab.bottom)
	}
	pressed, _, _ := asyncKeyState.Call(1)
	if inside || pressed&0x8000 != 0 {
		h.lastInside = now
		if inside {
			h.reveal()
		}
		return
	}
	if h.hidden || (h.anchorX == 0 && h.anchorY == 0) || now.Sub(h.lastInside) < 900*time.Millisecond {
		return
	}
	h.shownRect, h.hidden = r, true
	r = edgeTabRect(r, workArea(h.dock), h.anchorX, h.anchorY, dpiOf(h.dock))
	h.moveDock(r)
}

func (h *Host) reveal() {
	if !h.hidden {
		return
	}
	h.hidden = false
	h.lastInside = time.Now()
	h.moveDock(h.shownRect)
}

func (h *Host) moveDock(r rect) {
	position.Call(h.dock, 0, uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top), 0x0014)
	h.RefreshDock()
}

// The tab stays wholly in the work area, including monitors with negative origins.
func edgeTabRect(shown, work rect, ax, ay int, dpi uintptr) rect {
	thin, length := scaled(12, dpi), scaled(64, dpi)
	if ay == 0 && ax != 0 {
		y := max(work.top, min((shown.top+shown.bottom-length)/2, work.bottom-length))
		x := work.left
		if ax > 0 {
			x = work.right - thin
		}
		return rect{x, y, x + thin, y + length}
	}
	x := max(work.left, min((shown.left+shown.right-length)/2, work.right-length))
	y := work.top
	if ay > 0 {
		y = work.bottom - thin
	}
	return rect{x, y, x + length, y + thin}
}
