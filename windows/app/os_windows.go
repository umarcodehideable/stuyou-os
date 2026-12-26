package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	shell32      = syscall.NewLazyDLL("shell32.dll")
	getFolder    = shell32.NewProc("SHGetKnownFolderPath")
	shellExecute = shell32.NewProc("ShellExecuteW")
	freeMemory   = syscall.NewLazyDLL("ole32.dll").NewProc("CoTaskMemFree")
	messageBox   = syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
	folderIDs    = map[string]syscall.GUID{
		"Desktop":   {Data1: 0xB4BFCC3A, Data2: 0xDB2C, Data3: 0x424C, Data4: [8]byte{0xB0, 0x29, 0x7F, 0xE9, 0x9A, 0x87, 0xC6, 0x41}},
		"Documents": {Data1: 0xFDD39AD0, Data2: 0x238F, Data3: 0x46AF, Data4: [8]byte{0xAD, 0xB4, 0x6C, 0x85, 0x48, 0x03, 0x69, 0xC7}},
		"Pictures":  {Data1: 0x33E28130, Data2: 0x4E1E, Data3: 0x4676, Data4: [8]byte{0x83, 0x5A, 0x98, 0x39, 0x5C, 0x3B, 0xC3, 0xBB}},
		"Downloads": {Data1: 0x374DE290, Data2: 0x123F, Data3: 0x4565, Data4: [8]byte{0x91, 0x64, 0x39, 0xC4, 0x92, 0x5E, 0x46, 0x7B}},
		"Music":     {Data1: 0x4BD8D571, Data2: 0x6D19, Data3: 0x48D3, Data4: [8]byte{0xBE, 0x97, 0x42, 0x22, 0x20, 0x08, 0x0E, 0x43}},
		"Videos":    {Data1: 0x18989B1D, Data2: 0x99B5, Data3: 0x455B, Data4: [8]byte{0x84, 0x1C, 0xAB, 0x7C, 0x74, 0xE4, 0xDD, 0xFC}},
	}
)

// findFolders asks Windows for the real places, also when OneDrive moved them.
func findFolders() map[string]string {
	out := map[string]string{}
	for name, id := range folderIDs {
		var p *uint16
		r, _, _ := getFolder.Call(uintptr(unsafe.Pointer(&id)), 0, 0, uintptr(unsafe.Pointer(&p)))
		if r == 0 && p != nil {
			out[name] = syscall.UTF16ToString(unsafe.Slice(p, 32768)[:length(p)])
		}
		if p != nil {
			freeMemory.Call(uintptr(unsafe.Pointer(p)))
		}
	}
	return out
}

func length(p *uint16) int {
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(p), n*2)) != 0 {
		n++
	}
	return n
}

func system(parts ...string) string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(append([]string{root}, parts...)...)
}

// listPrograms asks Windows for the same list that its own Start menu shows.
func listPrograms() []program {
	c := exec.Command(system("System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command",
		"[Console]::OutputEncoding=[Text.Encoding]::UTF8; ConvertTo-Json -Compress @(Get-StartApps | Select-Object Name,AppID)")
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	b, err := c.Output()
	if err != nil {
		return nil
	}
	b = bytes.TrimSpace(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")))
	var list []program
	if json.Unmarshal(b, &list) != nil {
		var one program
		if json.Unmarshal(b, &one) == nil {
			list = []program{one}
		}
	}
	return list
}

func launchApp(id string) error {
	return exec.Command(system("explorer.exe"), `shell:AppsFolder\`+id).Start()
}

func openPath(p string) error {
	verb, _ := syscall.UTF16PtrFromString("open")
	file, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return err
	}
	var dir *uint16 // the folder that the file is in; a web address has none
	if filepath.IsAbs(p) {
		if dir, err = syscall.UTF16PtrFromString(filepath.Dir(p)); err != nil {
			return err
		}
	}
	r, _, _ := shellExecute.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), 0, uintptr(unsafe.Pointer(dir)), 1)
	if r <= 32 {
		return os.ErrNotExist
	}
	return nil
}

// show opens an address in its own window, without tabs or an address bar.
func show(url, size string) error {
	for _, base := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
		for _, rel := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			root := os.Getenv(base)
			if root == "" {
				continue
			}
			exe := filepath.Join(root, rel)
			if _, err := os.Stat(exe); err == nil {
				return exec.Command(exe, "--app="+url, size).Start()
			}
		}
	}
	return openPath(url)
}

func hidden(e fs.DirEntry) bool {
	i, err := e.Info()
	if err != nil {
		return true
	}
	a, ok := i.Sys().(*syscall.Win32FileAttributeData)
	return ok && a.FileAttributes&(syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM) != 0
}

func message(text string) {
	t, _ := syscall.UTF16PtrFromString(text)
	c, _ := syscall.UTF16PtrFromString("Stuyou OS")
	messageBox.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x40)
}

// showVersion keeps the version right in the Windows list of installed apps, also after an update.
// It changes only the entry that the installer made for this copy.
func showVersion() {
	me, err := os.Executable()
	if err != nil {
		return
	}
	name, _ := syscall.UTF16PtrFromString(`Software\Microsoft\Windows\CurrentVersion\Uninstall\StuyouOS`)
	var key syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, name, 0, syscall.KEY_QUERY_VALUE|syscall.KEY_SET_VALUE, &key) != nil {
		return // not installed with the installer
	}
	defer syscall.RegCloseKey(key)
	where, _ := syscall.UTF16PtrFromString("InstallLocation")
	var kind uint32
	buf := make([]uint16, 1024)
	size := uint32(len(buf) * 2)
	if syscall.RegQueryValueEx(key, where, nil, &kind, (*byte)(unsafe.Pointer(&buf[0])), &size) != nil || kind != syscall.REG_SZ {
		return
	}
	if !strings.EqualFold(filepath.Clean(syscall.UTF16ToString(buf)), filepath.Dir(me)) {
		return
	}
	value, _ := syscall.UTF16PtrFromString("DisplayVersion")
	text, _ := syscall.UTF16FromString(version)
	syscall.NewLazyDLL("advapi32.dll").NewProc("RegSetValueExW").Call(uintptr(key), uintptr(unsafe.Pointer(value)), 0,
		syscall.REG_SZ, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)*2))
}
