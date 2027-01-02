//go:build windows

package main

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"agy-byom/internal/version"
)

//go:embed antilocal.ico
var embeddedTrayIcon []byte

var (
	trayUser32                  = syscall.NewLazyDLL("user32.dll")
	trayShell32                 = syscall.NewLazyDLL("shell32.dll")
	trayKernel32                = syscall.NewLazyDLL("kernel32.dll")
	trayProcRegisterClassExW    = trayUser32.NewProc("RegisterClassExW")
	trayProcCreateWindowExW     = trayUser32.NewProc("CreateWindowExW")
	trayProcDestroyWindow       = trayUser32.NewProc("DestroyWindow")
	trayProcDefWindowProcW      = trayUser32.NewProc("DefWindowProcW")
	trayProcGetMessageW         = trayUser32.NewProc("GetMessageW")
	trayProcTranslateMessage    = trayUser32.NewProc("TranslateMessage")
	trayProcDispatchMessageW    = trayUser32.NewProc("DispatchMessageW")
	trayProcPostMessageW        = trayUser32.NewProc("PostMessageW")
	trayProcPostQuitMessage     = trayUser32.NewProc("PostQuitMessage")
	trayProcLoadImageW          = trayUser32.NewProc("LoadImageW")
	trayProcDestroyIcon         = trayUser32.NewProc("DestroyIcon")
	trayProcCreatePopupMenu     = trayUser32.NewProc("CreatePopupMenu")
	trayProcAppendMenuW         = trayUser32.NewProc("AppendMenuW")
	trayProcTrackPopupMenu      = trayUser32.NewProc("TrackPopupMenu")
	trayProcDestroyMenu         = trayUser32.NewProc("DestroyMenu")
	trayProcGetCursorPos        = trayUser32.NewProc("GetCursorPos")
	trayProcSetForegroundWindow = trayUser32.NewProc("SetForegroundWindow")
	trayProcShellNotifyIconW    = trayShell32.NewProc("Shell_NotifyIconW")
	trayProcGetModuleHandleW    = trayKernel32.NewProc("GetModuleHandleW")
)

const (
	wmApp             = 0x8000
	wmTrayCallback    = wmApp + 1
	wmTrayQuit        = wmApp + 2
	wmCommand         = 0x0111
	wmDestroy         = 0x0002
	wmLButtonUp       = 0x0202
	wmRButtonUp       = 0x0205
	wmContextMenu     = 0x007B
	nimAdd            = 0x00000000
	nimDelete         = 0x00000002
	nifMessage        = 0x00000001
	nifIcon           = 0x00000002
	nifTip            = 0x00000004
	mfString          = 0x00000000
	mfGrayed          = 0x00000001
	mfDisabled        = 0x00000002
	mfSeparator       = 0x00000800
	tpmBottomAlign    = 0x0020
	tpmRightButton    = 0x0002
	tpmReturnCmd      = 0x0100
	tpmNonNotify      = 0x0080
	imageIcon         = 1
	lrLoadFromFile    = 0x00000010
	lrDefaultSize     = 0x00000040
	cmdTrayStatus     = 1001
	cmdTrayOpenStatus = 1002
	cmdTrayOpenStudio = 1003
	cmdTrayExit       = 1004
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct {
	x int32
	y int32
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uTimeoutOrVer    uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         [16]byte
	hBalloonIcon     uintptr
}

type trayController struct {
	addr string
	stop func()
}

var activeTray *trayController

// startTrayIcon shows an AntiLocal icon in the Windows notification area
// (system tray) with hover status and a right/left-click menu to open AntiLocal
// Studio or exit AntiLocal cleanly. Set ANTILOCAL_NO_TRAY=1 (or AGY_BYOM_NO_TRAY=1) to disable.
func startTrayIcon(ctx context.Context, addr string, stop func()) {
	if strings.TrimSpace(os.Getenv("ANTILOCAL_NO_TRAY")) == "1" || strings.TrimSpace(os.Getenv("AGY_BYOM_NO_TRAY")) == "1" {
		return
	}
	ready := make(chan uintptr, 1)
	go runTrayLoop(addr, stop, ready)

	go func() {
		hwnd := <-ready
		if hwnd == 0 {
			return
		}
		<-ctx.Done()
		_, _, _ = trayProcPostMessageW.Call(hwnd, wmTrayQuit, 0, 0)
	}()
}

func runTrayLoop(addr string, stop func(), ready chan<- uintptr) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	activeTray = &trayController{addr: addr, stop: stop}

	hInst, _, _ := trayProcGetModuleHandleW.Call(0)
	className, _ := syscall.UTF16PtrFromString("AntiLocalTrayWindowClass")
	wndProc := syscall.NewCallback(trayWndProc)

	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   wndProc,
		hInstance:     hInst,
		lpszClassName: className,
	}
	_, _, _ = trayProcRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, _ := trayProcCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(className)),
		0,
		0, 0, 0, 0,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		ready <- 0
		return
	}

	hIcon, tempIco := loadEmbeddedTrayIcon()
	if tempIco != "" {
		defer os.Remove(tempIco)
	}
	if hIcon != 0 {
		defer trayProcDestroyIcon.Call(hIcon)
	}

	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = hwnd
	nid.uID = 1
	nid.uFlags = nifMessage | nifIcon | nifTip
	nid.uCallbackMessage = wmTrayCallback
	nid.hIcon = hIcon
	tip := fmt.Sprintf("AntiLocal v%s — Running (%s)", version.Version, addr)
	copyUTF16(nid.szTip[:], tip)

	_, _, _ = trayProcShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	defer func() {
		_, _, _ = trayProcShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
		_, _, _ = trayProcDestroyWindow.Call(hwnd)
	}()

	ready <- hwnd

	var msg winMsg
	for {
		ret, _, _ := trayProcGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		_, _, _ = trayProcTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = trayProcDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func trayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmTrayCallback:
		switch uint32(lParam & 0xFFFF) {
		case wmRButtonUp, wmLButtonUp, wmContextMenu:
			showTrayMenu(hwnd)
		}
		return 0
	case wmTrayQuit:
		_, _, _ = trayProcPostQuitMessage.Call(0)
		return 0
	case wmDestroy:
		_, _, _ = trayProcPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := trayProcDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func showTrayMenu(hwnd uintptr) {
	ctrl := activeTray
	if ctrl == nil {
		return
	}
	hMenu, _, _ := trayProcCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer trayProcDestroyMenu.Call(hMenu)

	appendMenuText(hMenu, mfString|mfGrayed|mfDisabled, cmdTrayStatus,
		fmt.Sprintf("AntiLocal v%s  (%s)", version.Version, ctrl.addr))
	_, _, _ = trayProcAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
	appendMenuText(hMenu, mfString, cmdTrayOpenStatus, "AntiLocal Status...")
	appendMenuText(hMenu, mfString, cmdTrayOpenStudio, "Open Full AntiLocal Studio")
	_, _, _ = trayProcAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
	appendMenuText(hMenu, mfString, cmdTrayExit, "Exit AntiLocal")

	var pt point
	_, _, _ = trayProcGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = trayProcSetForegroundWindow.Call(hwnd)

	cmd, _, _ := trayProcTrackPopupMenu.Call(
		hMenu,
		tpmBottomAlign|tpmRightButton|tpmReturnCmd|tpmNonNotify,
		uintptr(pt.x),
		uintptr(pt.y),
		0,
		hwnd,
		0,
	)
	switch cmd {
	case cmdTrayOpenStatus:
		openStatusAppWindow("http://" + ctrl.addr + "/status")
	case cmdTrayOpenStudio:
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", "http://"+ctrl.addr+"/studio").Start()
	case cmdTrayExit:
		if ctrl.stop != nil {
			ctrl.stop()
		}
	}
}

// openStatusAppWindow opens url in a frameless standalone app window (Edge or
// Chrome --app mode, no tabs or address bar) so it behaves like a compact
// native Windows dialog, falling back to the default browser if unavailable.
func openStatusAppWindow(url string) {
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Google", "Chrome", "Application", "chrome.exe"),
	}
	for _, exe := range candidates {
		if exe == "" {
			continue
		}
		if _, err := os.Stat(exe); err == nil {
			_ = exec.Command(exe, "--app="+url, "--window-size=580,690").Start()
			return
		}
	}
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func appendMenuText(hMenu uintptr, flags uint32, id uintptr, text string) {
	p, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	_, _, _ = trayProcAppendMenuW.Call(hMenu, uintptr(flags), id, uintptr(unsafe.Pointer(p)))
}

func loadEmbeddedTrayIcon() (uintptr, string) {
	if len(embeddedTrayIcon) == 0 {
		return 0, ""
	}
	tmpPath := filepath.Join(os.TempDir(), fmt.Sprintf("antilocal-tray-%d.ico", os.Getpid()))
	if err := os.WriteFile(tmpPath, embeddedTrayIcon, 0600); err != nil {
		return 0, ""
	}
	p, err := syscall.UTF16PtrFromString(tmpPath)
	if err != nil {
		_ = os.Remove(tmpPath)
		return 0, ""
	}
	hIcon, _, _ := trayProcLoadImageW.Call(
		0,
		uintptr(unsafe.Pointer(p)),
		imageIcon,
		0, 0,
		lrLoadFromFile|lrDefaultSize,
	)
	return hIcon, tmpPath
}

func copyUTF16(dst []uint16, s string) {
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return
	}
	if len(u) > len(dst) {
		u = u[:len(dst)]
		u[len(u)-1] = 0
	}
	copy(dst, u)
}
