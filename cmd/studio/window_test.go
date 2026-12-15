package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

// Simulate a launcher without touching the developer's desktop.
func TestWindowLauncher(t *testing.T) {
	switch os.Getenv("CGOTRANSLATOR_TEST_LAUNCHER") {
	case "error":
		os.Exit(1)
	case "ok":
		os.Exit(0)
	}
	for _, tc := range []struct {
		name          string
		launcher      string
		connect, want bool
	}{
		{"not installed", "", false, false},
		{"launch failed", "error", false, false},
		{"no connection", "ok", false, false},
		{"connected", "ok", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var cmd *exec.Cmd
			if tc.launcher != "" {
				cmd = exec.Command(os.Args[0], "-test.run=^TestWindowLauncher$")
				cmd.Env = append(os.Environ(), "CGOTRANSLATOR_TEST_LAUNCHER="+tc.launcher)
			}
			ready := make(chan struct{}, 1)
			if tc.connect {
				ready <- struct{}{}
			}
			if got := openWindow(cmd, ready, 150*time.Millisecond); got != tc.want {
				t.Fatalf("got %t, want %t", got, tc.want)
			}
		})
	}
}

func TestWindowProfile(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux browser lookup")
	}
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("PATH", dir)
	const url = "http://127.0.0.1:12345"
	if appWindow(url) != nil {
		t.Fatal("unexpected browser on empty PATH")
	}
	if err := os.WriteFile(filepath.Join(dir, "chromium"), []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
	cmd := appWindow(url)
	if cmd == nil || !slices.Contains(cmd.Args, "--app="+url) || !slices.Contains(cmd.Args, "--user-data-dir="+filepath.Join(dir, "CGoTranslator", "chromium")) {
		t.Fatalf("incorrect app mode or profile: %v", cmd)
	}
}
