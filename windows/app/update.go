package main

// Keeps Stuyou OS new. It asks Stuyou's website for the newest version, downloads it,
// and uses it the next time Stuyou OS is opened. Licence: GPL-3.0-or-later
//
// Nothing is used unless it was signed with Stuyou's private key, is newer than this
// version, and starts correctly. So a stolen website alone cannot send a false update.

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// windows/build.py fills these in. Updates are on only in Stuyou's own release.
var (
	version    = "0.0.0"
	updateSite = ""
)

//go:embed update_key.pem
var updateKey []byte

var updated atomic.Value // the version that is ready for the next start
var doing atomic.Value   // what the updater is doing now, shown in About
var lookNow = make(chan struct{}, 1)

type release struct {
	Version string
	Exe     struct {
		Sha256 string
		Size   int64
	}
}

// newer says if a is a later version than b. Anything unreadable is never newer.
func newer(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	if len(x) != 3 || len(y) != 3 {
		return false
	}
	for i := range x {
		n, e1 := strconv.ParseUint(x[i], 10, 16)
		m, e2 := strconv.ParseUint(y[i], 10, 16)
		if e1 != nil || e2 != nil {
			return false
		}
		if n != m {
			return n > m
		}
	}
	return false
}

func readRelease(b []byte) (r release, err error) {
	var box struct{ Data, Sig string }
	if err = json.Unmarshal(b, &box); err != nil {
		return
	}
	sig, err := base64.StdEncoding.DecodeString(box.Sig)
	if err != nil {
		return
	}
	p, _ := pem.Decode(updateKey)
	if p == nil {
		return r, errors.New("no key")
	}
	k, err := x509.ParsePKIXPublicKey(p.Bytes)
	if err != nil {
		return
	}
	pub, ok := k.(*rsa.PublicKey)
	if !ok {
		return r, errors.New("wrong key")
	}
	sum := sha256.Sum256([]byte("stuyou-os-update\n" + box.Data))
	if err = rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], sig); err != nil {
		return
	}
	err = json.Unmarshal([]byte(box.Data), &r)
	return
}

func fetch(name string, limit int64, to io.Writer) error {
	c := http.Client{Timeout: 20 * time.Minute}
	r, err := c.Get(updateSite + name)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return errors.New(r.Status)
	}
	n, err := io.Copy(to, io.LimitReader(r.Body, limit+1))
	if err == nil && n > limit {
		err = errors.New("too big")
	}
	return err
}

func update(me string) error {
	var b strings.Builder
	if err := fetch("update.json", 10000, &b); err != nil {
		return err
	}
	r, err := readRelease([]byte(b.String()))
	if err != nil {
		return err
	}
	have := version
	if v, ok := updated.Load().(string); ok {
		have = v
	}
	if !newer(r.Version, have) || r.Exe.Size <= 0 || r.Exe.Size > 200<<20 {
		return nil
	}
	doing.Store("downloading " + r.Version)
	fresh, old := me+".new.exe", me+".old"
	defer os.Remove(fresh)
	f, err := os.OpenFile(fresh, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	sum := sha256.New()
	err = fetch("stuyou-os.exe", r.Exe.Size, io.MultiWriter(f, sum))
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if hex.EncodeToString(sum.Sum(nil)) != r.Exe.Sha256 {
		return errors.New("damaged download")
	}
	// make sure that Windows can start it before it takes this one's place
	ctx, stop := context.WithTimeout(context.Background(), 2*time.Minute)
	defer stop()
	if err := exec.CommandContext(ctx, fresh, "--check").Run(); err != nil {
		return err
	}
	// a running program cannot be replaced, but it can be renamed
	if _, err := os.Stat(old); err == nil {
		if _, ok := updated.Load().(string); ok { // the running one was already moved away
			if err := os.Rename(fresh, me); err != nil {
				return err
			}
			updated.Store(r.Version)
			return nil
		}
		if err := os.Remove(old); err != nil {
			return err
		}
	}
	if err := os.Rename(me, old); err != nil {
		return err
	}
	if err := os.Rename(fresh, me); err != nil {
		os.Rename(old, me)
		return err
	}
	updated.Store(r.Version)
	return nil
}

// keepNew looks for a new version when Stuyou OS starts, every hour, and when About is opened.
func keepNew() {
	me, err := os.Executable()
	if err != nil || updateSite == "" {
		return
	}
	doing.Store("checking")
	os.Remove(me + ".old")
	time.Sleep(5 * time.Second) // let the window open first
	for {
		doing.Store("checking")
		wait := time.Hour
		if err := update(me); err != nil {
			doing.Store("failed: " + err.Error())
			wait = 5 * time.Minute
		} else {
			doing.Store("")
		}
		soonest := time.After(30 * time.Second) // never more often than this
		select {
		case <-time.After(wait):
		case <-lookNow:
			<-soonest
		}
	}
}
