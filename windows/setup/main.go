// Installer for Stuyou OS. Licence: GPL-3.0-or-later
//
// Downloads Stuyou OS, checks it, and installs it for the current user only.
// It needs no administrator rights. Run with /uninstall to remove Stuyou OS.
package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed setup.html
var page string

// where Stuyou OS is downloaded from
var source = "https://stuyou-os.vercel.app/apps/stuyou-os/stuyou-os.exe"

const appName, removerName = "Stuyou OS.exe", "Uninstall Stuyou OS.exe"

type status struct {
	State string `json:"state"`
	Step  string `json:"step"`
	Error string `json:"error"`
	Note  string `json:"note"`
	Got   int64  `json:"got"`
	Total int64  `json:"total"`
}

var (
	mu       sync.Mutex
	now      status
	windows  atomic.Int32
	everSeen atomic.Bool
	token    string
	host     string
)

func set(f func(*status)) { mu.Lock(); f(&now); mu.Unlock() }

var client = &http.Client{Timeout: 15 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
	if len(via) > 3 || r.URL.Scheme != via[0].URL.Scheme || r.URL.Host != via[0].URL.Host {
		return errors.New("moved to another site")
	}
	return nil
}}

func get(url string) (*http.Response, error) {
	r, err := client.Get(url)
	if err != nil {
		return nil, errors.New("The download did not work. Check your internet connection.")
	}
	if r.StatusCode != 200 {
		r.Body.Close()
		return nil, fmt.Errorf("The website did not send the file (error %d). Try again later.", r.StatusCode)
	}
	return r, nil
}

type counter struct{}

func (counter) Write(b []byte) (int, error) {
	set(func(s *status) { s.Got += int64(len(b)) })
	return len(b), nil
}

func install(desktop bool) (note string, err error) {
	dir := installDir()
	if dir == "" {
		return "", errors.New("Windows did not say where programs go. Restart the computer and try again.")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", errors.New("The folder for Stuyou OS could not be made.")
	}
	set(func(s *status) { s.Step = "Downloading Stuyou OS..." })
	r, err := get(source + ".sha256")
	if err != nil {
		return "", err
	}
	line, _ := io.ReadAll(io.LimitReader(r.Body, 200))
	r.Body.Close()
	want := strings.ToLower(strings.SplitN(strings.TrimSpace(string(line)), " ", 2)[0])
	if b, err := hex.DecodeString(want); err != nil || len(b) != 32 {
		return "", errors.New("The website sent something unexpected. Try again later.")
	}
	if r, err = get(source); err != nil {
		return "", err
	}
	defer r.Body.Close()
	set(func(s *status) { s.Total = r.ContentLength })
	fresh := filepath.Join(dir, "download.tmp")
	defer os.Remove(fresh)
	f, err := os.OpenFile(fresh, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return "", errors.New("The file could not be saved. Check that your disk is not full.")
	}
	sum := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, sum, counter{}), io.LimitReader(r.Body, 200<<20))
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return "", errors.New("The download stopped before it finished. Try again.")
	}
	set(func(s *status) { s.Step = "Checking the file..." })
	if hex.EncodeToString(sum.Sum(nil)) != want {
		return "", errors.New("The downloaded file was damaged, so it was not installed. Try again.")
	}
	set(func(s *status) { s.Step = "Installing..." })
	if err := os.Rename(fresh, filepath.Join(dir, appName)); err != nil {
		return "", errors.New("Stuyou OS is open. Close it, wait half a minute, then press Try again.")
	}
	// this installer also works as the uninstaller
	if me, err := os.Executable(); err == nil {
		if b, err := os.ReadFile(me); err == nil {
			err = os.WriteFile(filepath.Join(dir, removerName), b, 0o755)
			if err != nil && !strings.EqualFold(me, filepath.Join(dir, removerName)) {
				note = "The uninstaller could not be saved."
			}
		}
	}
	if err := register(dir, desktop); err != nil {
		note = "The shortcuts could not be made. You can open it from this folder: " + dir
	}
	// Stuyou OS writes its own version in the Windows list of apps
	ctx, stop := context.WithTimeout(context.Background(), 30*time.Second)
	defer stop()
	exec.CommandContext(ctx, filepath.Join(dir, appName), "--register").Run()
	return note, nil
}

func handle(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	if r.Host != host {
		http.Error(w, "Not allowed", 403)
		return
	}
	if r.Method == "GET" && r.URL.Path == "/" {
		h.Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, page)
		return
	}
	if r.Method != "POST" || r.URL.Path != "/api" || r.Header.Get("Origin") != "http://"+host ||
		subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Stuyou-Token")), []byte(token)) != 1 {
		http.Error(w, "Not allowed", 403)
		return
	}
	var q struct {
		Do      string
		Desktop bool
	}
	if json.NewDecoder(io.LimitReader(r.Body, 1000)).Decode(&q) != nil {
		http.Error(w, "Bad request", 400)
		return
	}
	h.Set("Content-Type", "application/json")
	switch q.Do {
	case "stay":
		windows.Add(1)
		everSeen.Store(true)
		defer windows.Add(-1)
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for {
			if _, err := io.WriteString(w, "\n"); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
				return
			case <-t.C:
			}
		}
	case "install":
		start := false
		set(func(s *status) {
			if s.State != "working" {
				*s, start = status{State: "working", Step: "Starting..."}, true
			}
		})
		if start {
			go func() {
				note, err := install(q.Desktop)
				set(func(s *status) {
					if err != nil {
						s.State, s.Error = "failed", err.Error()
					} else {
						s.State, s.Note = "done", note
					}
				})
			}()
		}
		io.WriteString(w, "{}")
	case "status":
		mu.Lock()
		s := now
		mu.Unlock()
		json.NewEncoder(w).Encode(s)
	case "open":
		mu.Lock()
		done := now.State == "done"
		mu.Unlock()
		if !done || start(filepath.Join(installDir(), appName)) != nil {
			http.Error(w, "{}", 400)
			return
		}
		io.WriteString(w, "{}")
	default:
		http.Error(w, "Bad request", 400)
	}
}

func main() {
	if len(os.Args) > 1 && strings.EqualFold(os.Args[1], "/uninstall") {
		if !ask("Remove Stuyou OS from this computer?\n\nClose Stuyou OS first. Notes that you made in it stay in your browser.") {
			return
		}
		if err := unregister(installDir()); err != nil {
			message("Stuyou OS could not be removed. Close it, wait half a minute, then try again.")
			return
		}
		message("Stuyou OS was removed.")
		return
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	page = strings.Replace(page, "<head>", `<head><script>window.STUYOU_TOKEN="`+token+`";(async function stay(){try{const r=await fetch("/api",{method:"POST",headers:{"X-Stuyou-Token":window.STUYOU_TOKEN},body:'{"do":"stay"}'}),d=r.body.getReader();while(!(await d.read()).done);}catch{}setTimeout(stay,1000)})()</script>`, 1)
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		message("The installer could not start. Restart the computer and try again.")
		return
	}
	host = l.Addr().String()
	go http.Serve(l, http.HandlerFunc(handle))
	if show("http://"+host+"/", "--window-size=600,560") != nil {
		message("The installer could not find a browser to open. Install Microsoft Edge or Google Chrome and try again.")
		return
	}
	// stop shortly after the window is closed, but never in the middle of installing
	for idle := 0; ; {
		time.Sleep(time.Second)
		mu.Lock()
		busy := now.State == "working"
		mu.Unlock()
		if windows.Load() > 0 || busy {
			idle = 0
			continue
		}
		idle++
		if everSeen.Load() && idle > 8 || idle > 180 {
			return
		}
	}
}
