package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-scopy/go-scopy/internal/domain"
)

func TestLaunchableAppPackagesHideServicesAndKeepSystemAndTVApps(t *testing.T) {
	for _, mode := range []string{"launcher-normal", "launcher-legacy"} {
		t.Run(mode, func(t *testing.T) {
			s, log := workspaceService(t, mode)
			apps, err := s.tool.ListLaunchableAppPackages(s.ctx, "phone-a")
			if err != nil || len(apps) != 3 {
				t.Fatalf("launcher list: %+v %v", apps, err)
			}
			for i, pkg := range []string{"com.android.settings", "com.example", "com.example.tv"} {
				if apps[i].Package != pkg || !apps[i].CanLaunch || apps[i].System != (i == 0) || len(apps[i].IconPNG) != 0 {
					t.Fatalf("incorrect launcher classification: %+v", apps[i])
				}
			}
			data, _ := os.ReadFile(log)
			commands := string(data)
			for _, forbidden := range []string{"forward", "push", "dumpsys", "stat -c", "sha256sum"} {
				if strings.Contains(commands, forbidden) {
					t.Fatalf("launcher query did metadata/icon work: %s", commands)
				}
			}
			if mode == "launcher-legacy" && !strings.Contains(commands, "shell pm query-activities") {
				t.Fatal("legacy query fallback was not used")
			}
		})
	}
}

func TestLaunchableQueryFailurePreservesListAndSurfacesError(t *testing.T) {
	for _, mode := range []string{"launcher-fail", "launcher-classification-fail"} {
		t.Run(mode, func(t *testing.T) {
			s, _ := workspaceService(t, mode)
			s.mu.Lock()
			s.setAppListing("phone-a", domain.AppListing{Apps: []domain.AppInfo{{Package: "com.previous", CanLaunch: true}}})
			s.mu.Unlock()
			s.FetchApps("phone-a")
			waitWorkspace(t, func() bool { return s.State().Apps["phone-a"].Error != "" })
			listing := s.State().Apps["phone-a"]
			if listing.Refreshing || len(listing.Apps) != 1 || listing.Apps[0].Package != "com.previous" {
				t.Fatalf("failed query silently replaced the previous list: %+v", listing)
			}
		})
	}
}

func TestFetchAppsUsesLauncherFilterBeforePublishing(t *testing.T) {
	s, _ := workspaceService(t, "launcher-normal")
	s.mu.Lock()
	s.setAppListing("phone-a", domain.AppListing{Apps: []domain.AppInfo{{Package: "com.example", APKPath: "/data/app/phone-a/base.apk", VersionCode: "42", CanLaunch: false}}})
	s.mu.Unlock()
	s.FetchApps("phone-a")
	waitWorkspace(t, func() bool {
		listing := s.State().Apps["phone-a"]
		return !listing.Refreshing && len(listing.Apps) == 3
	})
	for _, app := range s.State().Apps["phone-a"].Apps {
		if !app.CanLaunch || strings.Contains(app.Package, "service") || strings.Contains(app.Package, "provider") {
			t.Fatalf("background package or stale launcher flag reached the UI: %+v", app)
		}
	}
}

func TestLaunchableAppPackagesAcceptEmptyQuery(t *testing.T) {
	s, _ := workspaceService(t, "launcher-empty")
	apps, err := s.tool.ListLaunchableAppPackages(s.ctx, "phone-a")
	if err != nil || len(apps) != 0 {
		t.Fatalf("empty launcher list treated as a failure: %+v %v", apps, err)
	}
}

func TestAppCacheRejectsLegacyUnfilteredSnapshot(t *testing.T) {
	s := testService(t)
	const key = "legacy"
	dir := s.appCacheDir(key)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "apps.json"), []byte(`{"Version":1,"Apps":[{"Package":"com.background.service"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.loadAppCache(key); err == nil {
		t.Fatal("old unfiltered snapshot can repopulate the app cards")
	}
}
