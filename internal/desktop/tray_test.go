package desktop

import (
	"errors"
	"testing"

	"github.com/go-scopy/go-scopy/internal/domain"
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

type trayTestHost struct {
	config       app.Config
	status       app.StatusItemConfig
	hidden, quit bool
	statusErr    error
}

func (h *trayTestHost) OpenWindow(c app.Config, _ *ui.Canvas, _ func()) (app.WindowControl, error) {
	h.config = c
	return h, nil
}
func (h *trayTestHost) Close()                 {}
func (h *trayTestHost) Hide()                  { h.hidden = true }
func (h *trayTestHost) Show()                  { h.hidden = false }
func (h *trayTestHost) Frame() (ui.Rect, bool) { return ui.Rect{}, true }
func (h *trayTestHost) SetDockBadge(string)    {}
func (h *trayTestHost) Quit()                  { h.quit = true }
func (h *trayTestHost) AddStatusItem(c app.StatusItemConfig) (app.StatusItemControl, error) {
	h.status = c
	return h, h.statusErr
}
func (h *trayTestHost) SetIcon(app.StatusIcon) error { return nil }
func (h *trayTestHost) SetTooltip(string)            {}
func (h *trayTestHost) Remove()                      {}

func TestMainWindowCloseAndTrayExit(t *testing.T) {
	for _, mode := range []string{"background", "exit", "no-tray"} {
		t.Run(mode, func(t *testing.T) {
			h := &trayTestHost{}
			if mode == "no-tray" {
				h.statusErr = errors.New("unavailable")
			}
			app.UseApplicationRunner(func(start func(app.Host) error) error { return start(h) })
			t.Cleanup(func() { app.UseApplicationRunner(nil) })
			f := sample()
			f.state.Settings.ExitOnClose = mode == "exit"
			u := New(f)
			err := app.RunApplication(func(a *app.Application) error {
				u.SetApplication(a)
				w, err := a.OpenWindow(u.Config(), nil)
				if err != nil {
					return err
				}
				u.BindMainWindow(w)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			h.config.OnCloseRequest(func() { t.Fatal("should use application quit") })
			if mode != "background" {
				if !h.quit || h.hidden {
					t.Fatal("close did not exit without a usable background mode")
				}
				return
			}
			if !h.hidden || h.quit || u.windowClosed {
				t.Fatal("background close destroyed or did not hide the window")
			}
			h.status.OnClick(app.StatusClick{})
			if h.hidden {
				t.Fatal("tray activation did not restore window")
			}
			u.mainWindow.Hide()
			delivered := make(chan struct{})
			go func() { u.RequestShow(); close(delivered) }()
			<-delivered
			if !h.hidden {
				t.Fatal("launch callback touched the native window off the UI thread")
			}
			h.config.OnWake()
			if h.hidden {
				t.Fatal("later launch did not restore the background window on wake")
			}
			u.mainWindow.Hide()
			f.state.Sessions["live"] = domain.Session{}
			h.status.Menu()[2].OnSelect()
			if h.hidden || h.quit || !u.closing {
				t.Fatal("tray exit skipped active-session confirmation")
			}
			f.state.Sessions = map[string]domain.Session{}
			u.closing = false
			u.scriptWeb.dirty = true
			h.status.Menu()[2].OnSelect()
			if h.quit || !u.closing {
				t.Fatal("tray exit skipped unsaved-script confirmation")
			}
			u.allowClose()
			if !h.quit {
				t.Fatal("confirmed exit did not quit")
			}
		})
	}
}

func TestCloseBehaviorSetting(t *testing.T) {
	f := sample()
	u, s := openUI(t, f)
	u.section, u.category = "settings", "general"
	u.Wake()
	s.Driver().Pump()
	click(t, s, "退出程序")
	if !f.state.Settings.ExitOnClose {
		t.Fatal("exit choice was not saved")
	}
	s.Driver().Pump()
	click(t, s, "后台运行")
	if f.state.Settings.ExitOnClose {
		t.Fatal("background choice was not saved")
	}
}
