package desktop

import (
	"testing"

	"github.com/go-scopy/go-scopy/internal/domain"
	"github.com/vivaui/viva/headless"
)

func TestPackageLaunchUsesDeviceAndIslandSettings(t *testing.T) {
	const serial, pkg = "USB-DEMO-01", "com.qihoo.srouter.n300"
	phone := domain.DefaultVirtualPreferences()
	phone.Width, phone.Height, phone.DPI = 1000, 2200, 400
	phone.SystemDecorations, phone.DestroyOnClose = false, false
	phone.IMEPolicy = "fallback"
	phone.LastApp = "com.example.previous"
	tablet := domain.DefaultVirtualPreferences()
	tablet.Preset, tablet.Width, tablet.Height, tablet.DPI = "tablet", 1920, 1200, 240
	tablet.Keyboard, tablet.IMEPolicy = "uhid", "local"
	for _, tc := range []struct {
		name         string
		saved, want  domain.VirtualPreferences
		islandSerial string
		islandPreset virtualScreenPreset
		ended        bool
	}{
		{name: "saved custom phone", saved: phone, want: phone},
		{name: "saved tablet", saved: tablet, want: tablet},
		{name: "live tablet overrides saved phone", saved: domain.DefaultVirtualPreferences(), want: tablet, islandSerial: serial, islandPreset: screenTabletLandscape},
		{name: "live phone overrides saved tablet", saved: tablet, want: func() domain.VirtualPreferences {
			p := tablet
			p.Preset, p.Width, p.Height, p.DPI = "landscape", 2400, 1080, 420
			return p
		}(), islandSerial: serial, islandPreset: screenPhoneLandscape},
		{name: "other device island ignored", saved: phone, want: phone, islandSerial: "192.168.1.28:37001", islandPreset: screenTabletLandscape},
		{name: "ended island ignored", saved: phone, want: phone, islandSerial: serial, islandPreset: screenTabletLandscape, ended: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &toolbarBackend{fixture: sample()}
			f.state.Settings.VirtualDevices = map[string]domain.VirtualPreferences{serial: tc.saved}
			f.state.Settings.Devices = map[string]domain.Options{serial: {MaxSize: 1600, FPS: 45, Bitrate: 12}}
			f.state.Apps = map[string]domain.AppListing{serial: {Apps: []domain.AppInfo{{Package: pkg, Label: "360家庭防火墙", SizeBytes: 67968696}}}}
			u := New(f)
			u.deviceTab = "packages"
			u.apps.selected = map[string]bool{pkg: true}
			options := f.state.Settings.OptionsFor(serial)
			live := tc.islandSerial == serial && !tc.ended
			if tc.islandSerial != "" {
				islandOptions := domain.Options{MaxSize: 1200, FPS: 30, Bitrate: 8}
				id := domain.SessionID(tc.islandSerial, domain.SessionMirror)
				u.sessionWindows = map[string]*sessionWindow{id: {
					owner: u, serial: tc.islandSerial, kind: domain.SessionMirror, session: id,
					independentPreset: tc.islandPreset, options: islandOptions, ended: tc.ended,
				}}
				if live {
					options = islandOptions
				}
			}
			s, err := headless.Open(u.Config(), nil, headless.Options{Scale: 1.5})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			clean(t, s)
			click(t, s, "启动")
			want := domain.VirtualDisplay{
				Width: tc.want.Width, Height: tc.want.Height, DPI: tc.want.DPI,
				SystemDecorations: tc.want.SystemDecorations, DestroyOnClose: tc.want.DestroyOnClose,
				IMEPolicy: tc.want.IMEPolicy, StartApp: pkg, ReturnHome: live,
			}
			options.Keyboard = tc.want.Keyboard
			if f.action != "virtual" || f.serial != serial || f.display == nil || *f.display != want || f.options != options || f.record {
				t.Fatalf("wrong app launch: device=%s display=%+v options=%+v; want %+v %+v", f.serial, f.display, f.options, want, options)
			}
			prefs := u.state.Settings.VirtualOptionsFor(serial)
			wantPrefs := tc.want
			wantPrefs.LastApp = pkg
			if prefs != wantPrefs || !u.apps.selected[pkg] || u.vd.open || u.apps.menuFor != "" {
				t.Fatalf("launch changed selection/dialog state or lost preferences: %+v", prefs)
			}
		})
	}
}

func TestPackageLaunchUnavailableForOfflineDevice(t *testing.T) {
	f := &toolbarBackend{fixture: sample()}
	const serial, pkg = "USB-DEMO-01", "com.example.app"
	f.state.Devices[0].State = "offline"
	f.state.Apps = map[string]domain.AppListing{serial: {Apps: []domain.AppInfo{{Package: pkg}}}}
	u := New(f)
	u.deviceTab = "packages"
	s, err := headless.Open(u.Config(), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, ok := s.Hit("启动"); ok {
		t.Fatal("offline device has an enabled launch button")
	}
	u.launchPackageApp(serial, pkg)
	if f.display != nil {
		t.Fatal("offline device launched an app")
	}
}
