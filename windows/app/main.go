// Stuyou OS for Windows, in one file. Licence: GPL-3.0-or-later
//
// Opens Stuyou OS in its own window and lets it show real folders and programs.
// It answers only this computer (127.0.0.1) and only the Stuyou OS page.
// It can look at files and open them. It cannot change or delete them.
// Stuyou's own release also updates itself (see update.go).
package main

import (
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

//go:embed index.html
var page string

const host = "127.0.0.1:47821"
const origin = "http://" + host

// games that open in a clean window (the same ids are in GAMES in index.html)
var sites = map[string]string{"syllabi": "https://www.syllabi.mv/games?play", "meeru": "https://play.meeruridergame.com/"}

type program struct{ Name, AppID string }

var (
	token     string
	folders   = map[string]string{}
	order     = []string{"Desktop", "Documents", "Pictures", "Downloads", "Music", "Videos"}
	programs  []program
	scanned   = make(chan struct{})
	windows   atomic.Int32 // open Stuyou OS windows
	everSeen  atomic.Bool
	errDenied = errors.New("denied")
	errBad    = errors.New("bad")
)

type request struct {
	Do, ID, Root, Site string
	Parts              []string
}

func setup() {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	for name, p := range findFolders() {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			if real, err := filepath.EvalSymlinks(p); err == nil {
				p = real
			}
			folders[name] = p
		}
	}
	// the page keeps one request open, so this program knows when its window is closed
	stay := `<script>window.STUYOU_TOKEN="` + token + `";(async function stay(){try{const r=await fetch("/api",{method:"POST",headers:{"Content-Type":"application/json","X-Stuyou-Token":window.STUYOU_TOKEN},body:'{"do":"stay"}'}),d=r.body.getReader();while(!(await d.read()).done);}catch{}setTimeout(stay,2000)})()</script>`
	page = strings.Replace(page, "<head>", "<head>"+stay, 1)
}

// realPath turns a request into a path and refuses anything outside the allowed folders.
func realPath(q request) (string, error) {
	base, ok := folders[q.Root]
	if !ok {
		return "", errBad
	}
	p := base
	for _, x := range q.Parts {
		if x == "" || x == "." || x == ".." || strings.ContainsAny(x, "/\\:\x00") {
			return "", errDenied
		}
		p = filepath.Join(p, x)
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(base, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errDenied
	}
	return real, nil
}

func common(w http.ResponseWriter, kind string) {
	h := w.Header()
	h.Set("Content-Type", kind)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
}

func reply(w http.ResponseWriter, code int, v any) {
	common(w, "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errDenied) || errors.Is(err, os.ErrPermission):
		reply(w, 403, map[string]string{"error": "That file or folder is not allowed."})
	case errors.Is(err, errBad):
		reply(w, 400, map[string]string{"error": "That request was not understood."})
	default:
		reply(w, 404, map[string]string{"error": "Windows could not open that."})
	}
}

func handle(w http.ResponseWriter, r *http.Request) {
	if r.Host != host {
		reply(w, 403, map[string]string{"error": "Not allowed"})
		return
	}
	if r.Method == "GET" && (r.URL.Path == "/" || r.URL.Path == "/index.html") {
		common(w, "text/html; charset=utf-8")
		io.WriteString(w, page)
		return
	}
	if r.Method != "POST" || r.URL.Path != "/api" {
		reply(w, 404, map[string]string{"error": "Not found"})
		return
	}
	if r.Header.Get("Origin") != origin || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Stuyou-Token")), []byte(token)) != 1 {
		reply(w, 403, map[string]string{"error": "Not allowed"})
		return
	}
	var q request
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 100_000)).Decode(&q) != nil {
		fail(w, errBad)
		return
	}
	ok := func(err error) {
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, 200, map[string]bool{"ok": true})
	}
	switch q.Do {
	case "stay":
		windows.Add(1)
		everSeen.Store(true)
		defer windows.Add(-1)
		common(w, "text/plain")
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
	case "update":
		ready, _ := updated.Load().(string)
		now, _ := doing.Load().(string)
		if q.ID == "look" { // About was opened
			select {
			case lookNow <- struct{}{}:
			default:
			}
		}
		reply(w, 200, map[string]any{"auto": updateSite != "", "ready": ready, "doing": now})
	case "folders":
		list := []string{}
		for _, n := range order {
			if _, ok := folders[n]; ok {
				list = append(list, n)
			}
		}
		reply(w, 200, list)
	case "programs":
		select {
		case <-scanned:
		case <-time.After(65 * time.Second):
			reply(w, 200, []int{})
			return
		}
		list := []map[string]string{}
		for i, p := range programs {
			list = append(list, map[string]string{"id": strconv.Itoa(i), "name": p.Name})
		}
		reply(w, 200, list)
	case "launch":
		select {
		case <-scanned:
		default:
			fail(w, errBad)
			return
		}
		i, err := strconv.Atoi(q.ID)
		if err != nil || i < 0 || i >= len(programs) {
			fail(w, errBad)
			return
		}
		ok(launchApp(programs[i].AppID))
	case "window":
		u, found := sites[q.Site]
		if !found {
			fail(w, errBad)
			return
		}
		ok(show(u, "--window-size=1100,760"))
	case "list":
		p, err := realPath(q)
		if err != nil {
			fail(w, err)
			return
		}
		items, err := os.ReadDir(p)
		if err != nil {
			fail(w, err)
			return
		}
		list := []map[string]any{}
		for _, e := range items {
			if strings.HasPrefix(e.Name(), ".") || hidden(e) {
				continue
			}
			dir := e.IsDir()
			if !dir && !e.Type().IsRegular() {
				if st, err := os.Stat(filepath.Join(p, e.Name())); err == nil {
					dir = st.IsDir()
				}
			}
			list = append(list, map[string]any{"name": e.Name(), "dir": dir})
		}
		reply(w, 200, list)
	case "open", "read":
		p, err := realPath(q)
		if err != nil {
			fail(w, err)
			return
		}
		f, err := os.Open(p)
		if err != nil {
			fail(w, err)
			return
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil || st.IsDir() {
			fail(w, os.ErrNotExist)
			return
		}
		if q.Do == "open" {
			f.Close()
			ok(openPath(p))
			return
		}
		kind := mime.TypeByExtension(filepath.Ext(p))
		if kind == "" {
			kind = "application/octet-stream"
		}
		common(w, kind)
		w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
		io.Copy(w, f)
	default:
		fail(w, errBad)
	}
}

func alreadyRunning() bool {
	c := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{}}
	r, err := c.Get(origin + "/")
	if err != nil {
		return false
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 4000))
	return strings.Contains(string(b), "STUYOU_TOKEN=")
}

func scan() {
	defer close(scanned)
	for _, p := range listPrograms() {
		if p.Name != "" && p.AppID != "" && !strings.Contains(strings.ToLower(p.Name), "uninstall") {
			programs = append(programs, p)
		}
	}
	sort.Slice(programs, func(a, b int) bool { return strings.ToLower(programs[a].Name) < strings.ToLower(programs[b].Name) })
}

// waitForClose returns about half a minute after the last Stuyou OS window is closed.
func waitForClose(step time.Duration) {
	for idle := 0; ; {
		time.Sleep(step)
		if windows.Load() > 0 {
			idle = 0
			continue
		}
		idle++
		if everSeen.Load() && idle >= 6 || idle >= 60 {
			return
		}
	}
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--check" { // a new version is tried out this way before it is used
		return
	}
	showVersion()
	if len(os.Args) > 1 && os.Args[1] == "--register" { // the installer asks for this
		return
	}
	if alreadyRunning() {
		show(origin+"/", "--start-fullscreen")
		return
	}
	l, err := net.Listen("tcp4", host)
	if err != nil {
		message("Stuyou OS could not start, because another program is using its place (port 47821).\n\nRestart the computer and try again.")
		return
	}
	setup()
	go scan()
	go keepNew()
	go http.Serve(l, http.HandlerFunc(handle))
	if err := show(origin+"/", "--start-fullscreen"); err != nil {
		message("Stuyou OS could not find a browser to open. Install Microsoft Edge or Google Chrome and try again.")
		return
	}
	waitForClose(5 * time.Second)
}
