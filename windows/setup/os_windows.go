package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	messageBox   = syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
	shellExecute = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")
)

func installDir() string {
	if base := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(base) {
		return filepath.Join(base, "Programs", "Stuyou OS")
	}
	return ""
}

func box(text string, kind uintptr) uintptr {
	t, _ := syscall.UTF16PtrFromString(text)
	c, _ := syscall.UTF16PtrFromString("Stuyou OS")
	r, _, _ := messageBox.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), kind)
	return r
}
func message(text string)  { box(text, 0x40) }
func ask(text string) bool { return box(text, 0x4|0x20) == 6 }

// powershell runs a fixed script without a window. Folder names go in as variables, never as code.
func powershell(script string, vars ...string) *exec.Cmd {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	c := exec.Command(filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", script)
	c.Env = append(os.Environ(), vars...)
	c.Dir = root // so that the install folder is not in use
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c
}

func register(dir string, desktop bool) error {
	d := "0"
	if desktop {
		d = "1"
	}
	return powershell(`$ErrorActionPreference='Stop'
$dir=$env:STUYOU_DIR; $exe=Join-Path $dir 'Stuyou OS.exe'; $un=Join-Path $dir 'Uninstall Stuyou OS.exe'
$k='HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\StuyouOS'
New-Item -Path $k -Force | Out-Null
$v=@{DisplayName='Stuyou OS';Publisher='Stuyou';DisplayIcon=$exe;InstallLocation=$dir;URLInfoAbout='https://stuyou-os.vercel.app';UninstallString=('"'+$un+'" /uninstall')}
foreach($n in $v.Keys){New-ItemProperty -Path $k -Name $n -Value $v[$n] -PropertyType String -Force | Out-Null}
foreach($n in 'NoModify','NoRepair'){New-ItemProperty -Path $k -Name $n -Value 1 -PropertyType DWord -Force | Out-Null}
New-ItemProperty -Path $k -Name EstimatedSize -Value ([int]((Get-ChildItem -LiteralPath $dir -File | Measure-Object Length -Sum).Sum/1KB)) -PropertyType DWord -Force | Out-Null
$sh=New-Object -ComObject WScript.Shell
$to=@([Environment]::GetFolderPath('Programs')); if($env:STUYOU_DESKTOP -eq '1'){$to+=[Environment]::GetFolderPath('Desktop')}
foreach($t in $to){$l=$sh.CreateShortcut((Join-Path $t 'Stuyou OS.lnk'));$l.TargetPath=$exe;$l.WorkingDirectory=$dir;$l.Description='Stuyou OS';$l.Save()}`,
		"STUYOU_DIR="+dir, "STUYOU_DESKTOP="+d).Run()
}

func unregister(dir string) error {
	if dir == "" {
		return errors.New("no folder")
	}
	if err := os.Remove(filepath.Join(dir, appName)); err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, x := range []string{".old", ".new.exe"} { // left over from updates
		os.Remove(filepath.Join(dir, appName+x))
	}
	err := powershell(`foreach($p in 'Programs','Desktop'){$l=Join-Path ([Environment]::GetFolderPath($p)) 'Stuyou OS.lnk'; if(Test-Path -LiteralPath $l){Remove-Item -LiteralPath $l -Force}}
$k='HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\StuyouOS'; if(Test-Path $k){Remove-Item -Path $k -Force}`).Run()
	// this program cannot delete itself while it runs, so a hidden helper waits until it has closed
	powershell(`for($i=0;$i -lt 600;$i++){Start-Sleep 1; $f=Join-Path $env:STUYOU_DIR 'Uninstall Stuyou OS.exe'; Remove-Item -LiteralPath $f -Force -ErrorAction SilentlyContinue; if(-not (Test-Path -LiteralPath $f)){break}}
if((Test-Path -LiteralPath $env:STUYOU_DIR) -and -not (Get-ChildItem -LiteralPath $env:STUYOU_DIR -Force)){Remove-Item -LiteralPath $env:STUYOU_DIR -Force}`, "STUYOU_DIR="+dir).Start()
	return err
}

func start(exe string) error {
	c := exec.Command(exe)
	c.Dir = filepath.Dir(exe)
	return c.Start()
}

// show opens an address in its own window, without tabs or an address bar.
func show(url, size string) error {
	for _, base := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
		for _, rel := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			if root := os.Getenv(base); root != "" {
				if exe := filepath.Join(root, rel); exists(exe) {
					return exec.Command(exe, "--app="+url, size).Start()
				}
			}
		}
	}
	verb, _ := syscall.UTF16PtrFromString("open")
	u, _ := syscall.UTF16PtrFromString(url)
	if r, _, _ := shellExecute.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(u)), 0, 0, 1); r <= 32 {
		return errors.New("no browser")
	}
	return nil
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }
