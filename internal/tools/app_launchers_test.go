package tools

import "testing"

func TestParseLauncherPackages(t *testing.T) {
	packages, err := parseLauncherPackages("com.example/.MainActivity\r\ncom.example/com.example.Alias$Activity\r\nandroid/.Settings\r\n")
	if err != nil || len(packages) != 2 || !packages["com.example"] || !packages["android"] {
		t.Fatalf("launcher components were not deduplicated: %+v %v", packages, err)
	}
	for _, text := range []string{"", "\r\n", "No activities found\r\n"} {
		packages, err := parseLauncherPackages(text)
		if err != nil || len(packages) != 0 {
			t.Fatalf("empty launcher query %q: %+v %v", text, packages, err)
		}
	}
	for _, text := range []string{
		"Unknown command: query-activities", "SecurityException: permission denied",
		"com.example/.MainActivity\nError: could not access /data/system",
		"/data/app/base.apk", "package:com.example", "1 activities found:",
	} {
		if _, err := parseLauncherPackages(text); err == nil {
			t.Fatalf("accepted malformed launcher response %q", text)
		}
	}
}
