package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

func browserCandidates() []string {
	if runtime.GOOS != "windows" {
		return []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "microsoft-edge-stable", "brave-browser"}
	}
	var paths []string
	for _, rel := range []string{
		"Microsoft/Edge/Application/msedge.exe",
		"Google/Chrome/Application/chrome.exe",
		"Chromium/Application/chrome.exe",
		"BraveSoftware/Brave-Browser/Application/brave.exe",
	} {
		for _, key := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
			if root := os.Getenv(key); filepath.IsAbs(root) {
				paths = append(paths, filepath.Join(root, rel))
			}
		}
	}
	return append(paths, "msedge.exe", "chrome.exe", "chromium.exe", "brave.exe")
}

func appWindow(url string) *exec.Cmd {
	cache, err := os.UserCacheDir()
	if err != nil || !filepath.IsAbs(cache) {
		return nil
	}
	for _, candidate := range browserCandidates() {
		path, err := exec.LookPath(candidate)
		if err != nil {
			continue
		}
		// Keep the translator separate from personal browser windows and profiles.
		profile := filepath.Join(cache, "CGoTranslator", filepath.Base(path))
		return exec.Command(path, "--app="+url, "--user-data-dir="+profile,
			"--no-first-run", "--no-default-browser-check", "--disable-background-mode",
			"--window-size=1360,880", "--class=CGoTranslator")
	}
	return nil
}

// An existing Chromium instance can take over and let the launcher exit
// successfully before the new window connects. Wait for the UI's live stream.
func openWindow(cmd *exec.Cmd, ready <-chan struct{}, timeout time.Duration) bool {
	if cmd == nil {
		return false
	}
	if err := cmd.Start(); err != nil {
		log.Printf("Не удалось запустить окно: %v", err)
		return false
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case <-ready:
			return true
		case err := <-done:
			if err != nil {
				log.Printf("Браузер завершился с ошибкой: %v", err)
				return false
			}
		case <-timer.C:
			return false
		}
	}
}

func openDefaultBrowser(url string) {
	cmd := exec.Command("xdg-open", url)
	if runtime.GOOS == "windows" {
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
	}
	if err := cmd.Run(); err != nil {
		log.Printf("Откройте %s в браузере (%v)", url, err)
	}
}

func (s *studio) notifyWindow() {
	select {
	case s.ready <- struct{}{}:
	default:
	}
}

func (s *studio) openAndWait(url string, browser bool) {
	if browser || !openWindow(appWindow(url), s.ready, 10*time.Second) {
		go openDefaultBrowser(url)
		select {
		case <-s.ready:
		case <-time.After(30 * time.Second):
			return
		}
	}
	// Allow reloads to reconnect without leaving a background server running.
	for {
		select {
		case <-s.ready:
		case <-time.After(3 * time.Second):
			if s.live.Load() == 0 {
				return
			}
		}
	}
}
