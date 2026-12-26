//go:build !windows

package main

// Stand-ins, used only to test the shared part on Linux.

import (
	"fmt"
	"io/fs"
	"os"
)

func findFolders() map[string]string {
	return map[string]string{"Desktop": os.TempDir()}
}
func listPrograms() []program {
	return []program{{"Microsoft Word", "Word.App"}, {"Claude", "Claude_x!App"}, {"Uninstall X", "u"}}
}
func launchApp(id string) error   { fmt.Println("APP", id); return nil }
func openPath(p string) error     { fmt.Println("OPEN", p); return nil }
func show(url, size string) error { fmt.Println("SHOW", url, size); return nil }
func hidden(fs.DirEntry) bool     { return false }
func message(t string)            { fmt.Println("MESSAGE", t) }
func showVersion()                { fmt.Println("VERSION", version) }
