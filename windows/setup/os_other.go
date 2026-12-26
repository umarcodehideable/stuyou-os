//go:build !windows

package main

// Stand-ins, used only to test the shared part on Linux.

import (
	"fmt"
	"os"
)

func installDir() string                 { return os.Getenv("STUYOU_TEST_DIR") }
func message(t string)                   { fmt.Println("MESSAGE", t) }
func ask(t string) bool                  { fmt.Println("ASK", t); return true }
func register(d string, desk bool) error { fmt.Println("REGISTER", d, desk); return nil }
func unregister(d string) error          { fmt.Println("UNREGISTER", d); return nil }
func start(exe string) error             { fmt.Println("START", exe); return nil }
func show(url, size string) error        { fmt.Println("SHOW", url); return nil }
