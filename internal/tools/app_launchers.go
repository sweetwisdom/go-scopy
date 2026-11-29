package tools

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var launcherComponent = regexp.MustCompile(`^([a-zA-Z0-9_]+(?:\.[a-zA-Z0-9_]+)*)/[a-zA-Z0-9_.$]+$`)

// ListLaunchableAppPackages mirrors the launcher-entry filter used by GameScrcpy.
// Package queries retain lazy icon loading and include phone and TV launchers.
func (t Tools) ListLaunchableAppPackages(ctx context.Context, serial string) ([]AppInfo, error) {
	apps, err := t.ListAppPackages(ctx, serial)
	if err != nil {
		return nil, err
	}
	launchers := map[string]bool{}
	for _, category := range []string{"android.intent.category.LAUNCHER", "android.intent.category.LEANBACK_LAUNCHER"} {
		packages, err := t.launcherPackages(ctx, serial, category)
		if err != nil {
			return nil, fmt.Errorf("读取应用桌面入口失败：%w", err)
		}
		for pkg := range packages {
			launchers[pkg] = true
		}
	}
	shown := make([]AppInfo, 0, len(apps))
	for _, app := range apps {
		if launchers[app.Package] {
			app.CanLaunch = true
			shown = append(shown, app)
		}
	}
	return shown, nil
}

func (t Tools) launcherPackages(ctx context.Context, serial, category string) (map[string]bool, error) {
	var failures []error
	for _, command := range [][]string{{"cmd", "package"}, {"pm"}} {
		// MATCH_DISABLED_COMPONENTS | MATCH_DISABLED_UNTIL_USED_COMPONENTS, as in GameScrcpy.
		args := append(command, "query-activities", "--brief", "--components", "--user", "current", "--query-flags", "33280", "-a", "android.intent.action.MAIN", "-c", category)
		out, err := t.Device(ctx, serial, append([]string{"shell"}, args...)...)
		if err == nil {
			var packages map[string]bool
			packages, err = parseLauncherPackages(string(out))
			if err == nil {
				return packages, nil
			}
		}
		failures = append(failures, err)
		if ctx.Err() != nil {
			break
		}
	}
	return nil, errors.Join(failures...)
}

func parseLauncherPackages(text string) (map[string]bool, error) {
	packages := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line == "No activities found" {
			continue
		}
		match := launcherComponent.FindStringSubmatch(line)
		if match == nil {
			return nil, fmt.Errorf("无法识别应用桌面入口返回内容：%.200s", line)
		}
		packages[match[1]] = true
	}
	return packages, nil
}
