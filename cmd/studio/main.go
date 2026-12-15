// Command studio serves the embedded interface on an ephemeral loopback port.
package main

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"
)

//go:embed web
var assets embed.FS

func main() {
	worker := flag.Bool("worker", false, "process one translation on stdin")
	browser := flag.Bool("browser", false, "open a regular tab in the default browser")
	headless := flag.Bool("no-browser", false, "print the local URL and keep serving until stopped")
	flag.Parse()
	if *worker {
		var in request
		if err := json.NewDecoder(os.Stdin).Decode(&in); err != nil {
			log.Fatal(err)
		}
		if err := json.NewEncoder(os.Stdout).Encode(analyze(in)); err != nil {
			log.Fatal(err)
		}
		return
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	host := ln.Addr().String()
	url := "http://" + host
	fmt.Println(url)
	app := &studio{host: host, ready: make(chan struct{}, 1), slots: make(chan struct{}, 2)}
	srv := &http.Server{Handler: app.handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second}
	if !*headless {
		go func() {
			app.openAndWait(url, *browser)
			srv.Close()
		}()
	}
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

type studio struct {
	host  string
	live  atomic.Int32
	ready chan struct{}
	slots chan struct{}
}

func (s *studio) handler() http.Handler {
	web, _ := fs.Sub(assets, "web")
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServer(http.FS(web)))
	mux.HandleFunc("GET /live", func(w http.ResponseWriter, r *http.Request) {
		s.live.Add(1)
		s.notifyWindow()
		defer func() {
			s.live.Add(-1)
			s.notifyWindow()
		}()
		w.Header().Set("Content-Type", "text/event-stream")
		tick := time.NewTicker(10 * time.Second)
		defer tick.Stop()
		for {
			if _, err := fmt.Fprint(w, ": live\n\n"); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
				return
			case <-tick.C:
			}
		}
	})
	mux.HandleFunc("POST /translate", s.translate)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); r.Host != s.host || (origin != "" && origin != "http://"+s.host) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		// Some Windows systems associate .js with text/plain, which
		// browsers reject for ES modules.
		if strings.HasSuffix(r.URL.Path, ".js") {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *studio) translate(w http.ResponseWriter, r *http.Request) {
	var in request
	if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&in) != nil ||
		(in.From != "go" && in.From != "c") || (in.To != "go" && in.To != "c") || len(in.Name) > 1024 {
		http.Error(w, "Некорректные параметры трансляции", 400)
		return
	}
	if len(in.Source) > 256<<10 {
		http.Error(w, "Максимальный размер исходника — 256 КиБ", 413)
		return
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-r.Context().Done():
		return
	}
	// Isolate the global debug logger and interrupt a stuck translator without
	// losing the editor session. The source is data, never executed.
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	exe, err := os.Executable()
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	cmd := exec.CommandContext(ctx, exe, "-worker")
	input, _ := json.Marshal(in)
	cmd.Stdin = bytes.NewReader(input)
	data, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			http.Error(w, "Трансляция заняла больше 5 секунд", 504)
		} else {
			http.Error(w, "Ошибка транслятора. Проверьте код и глубину вложенности.", 500)
		}
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(data)
}
