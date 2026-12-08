package desktop

import (
	"github.com/go-scopy/go-scopy/internal/brand"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/flex"
	"github.com/vivaui/viva/ui"
)

// BindMainWindow installs the tray only after the main window can be restored.
func (u *UI) BindMainWindow(window *app.Window) {
	u.mainWindow = window
	item, err := u.application.AddStatusItem(app.StatusItemConfig{
		Tooltip: "Go-Scopy", Icon: brand.WindowIcon().StatusIcon(32),
		OnClick: func(app.StatusClick) { u.showMainWindow() },
		Menu: func() []app.MenuItem {
			return []app.MenuItem{
				{Title: "打开主窗口", OnSelect: u.showMainWindow},
				{Separator: true},
				{Title: "退出", OnSelect: func() { u.requestExit(u.application.Quit) }},
			}
		},
	})
	if err != nil {
		u.notice = "托盘不可用，关闭窗口将退出程序：" + err.Error()
		return
	}
	u.tray = item
	u.application.OnQuitRequest(u.requestExit)
}

func (u *UI) showMainWindow() {
	if u.mainWindow != nil {
		u.mainWindow.Show()
		u.wake.Invalidate()
	}
}

// RequestShow queues activation from a later launch onto the window thread.
func (u *UI) RequestShow() {
	u.showRequested.Store(true)
	u.wake.Invalidate()
}

func (u *UI) requestExit(allow func()) {
	u.state = u.backend.State()
	if len(u.state.Sessions) > 0 || u.scriptWeb.dirty {
		u.closing = true
		u.allowClose = allow
		u.showMainWindow()
		u.wake.Invalidate()
		return
	}
	u.closeFileWeb()
	u.closeTerminals()
	u.closeScriptWeb()
	u.closeSessionWindows()
	allow()
}

func (u *UI) closeBehaviorSettings(f *flex.Frame) {
	u.card(f, func() {
		f.Text("关闭主窗口时").FontSize(15).Weight(ui.WeightMedium)
		u.small(f, "后台运行会隐藏到托盘，投屏与录屏继续；可从托盘菜单退出程序。")
		f.Row().Gap(10).Children(func() {
			for _, option := range []struct {
				key, label string
				exit       bool
			}{{"close-background", "后台运行", false}, {"close-exit", "退出程序", true}} {
				button := f.Button(u.id(option.key), option.label)
				if u.state.Settings.ExitOnClose != option.exit {
					button = button.Outline()
				}
				if button.Clicked() {
					s := u.state.Settings
					s.ExitOnClose = option.exit
					u.backend.Save(s)
				}
			}
		})
	})
}
