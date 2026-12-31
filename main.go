// Task Manager Derby races the programs open on your computer. Whichever
// works your computer hardest wins.
package main

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
)

//go:embed race.html
var page string

// The commentator, recorded beforehand, one numbered file per line. The
// recordings come with the released program, not with the source; without them
// the race runs with captions only.
//
//go:embed voice
var voice embed.FS

// The window can't reach the internet: every address lookup fails. WebView2,
// the browser engine built into Windows, contacts Microsoft in the background
// otherwise.
const engineFlags = `--host-resolver-rules="MAP * ~NOTFOUND" --no-proxy-server --disable-background-networking --disable-component-update --disable-domain-reliability --disable-sync --disable-breakpad --no-pings`

func init() { runtime.LockOSThread() } // windows must live on the first thread

func main() {
	user32 := syscall.NewLazyDLL("user32.dll")
	user32.NewProc("SetProcessDpiAwarenessContext").Call(^uintptr(3)) // per monitor, v2
	os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", engineFlags)   // for this program only
	scratch := filepath.Join(os.TempDir(), "TaskManagerDerby")
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:      scratch,
		AutoFocus:     true,
		WindowOptions: webview2.WindowOptions{Title: "Task Manager Derby", Width: 540, Height: 960, Center: true, IconId: 1},
	})
	if w == nil {
		text, _ := syscall.UTF16PtrFromString("Task Manager Derby needs Microsoft Edge WebView2, which is missing from this computer.")
		title, _ := syscall.UTF16PtrFromString("Task Manager Derby")
		user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), 0x30)
		return
	}
	dark := int32(1)
	syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute").Call(uintptr(w.Window()), 20, uintptr(unsafe.Pointer(&dark)), 4)
	place(user32, uintptr(w.Window()), w)
	setIcons(user32, uintptr(w.Window()))
	w.Bind("samplePrograms", NewSampler().Sample)
	w.Bind("voiceClip", func(i int) ([]byte, error) { return voice.ReadFile(fmt.Sprintf("voice/%03d.mp3", i)) })
	w.SetHtml(page)
	w.Run()
	w.Destroy()
	for range 20 { // the engine takes a moment to let go of its working files
		if os.RemoveAll(scratch) == nil {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
}

type rect struct{ left, top, right, bottom int32 }

// place gives the window the tall 9:16 shape of a phone video.
func place(user32 *syscall.LazyDLL, hwnd uintptr, w webview2.WebView) {
	dpi, _, _ := user32.NewProc("GetDpiForWindow").Call(hwnd)
	info := struct {
		size          uint32
		monitor, work rect
		flags         uint32
	}{size: 40}
	monitor, _, _ := user32.NewProc("MonitorFromWindow").Call(hwnd, 2)
	if ok, _, _ := user32.NewProc("GetMonitorInfoW").Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 || dpi == 0 {
		return
	}
	var outer, inner rect
	user32.NewProc("GetWindowRect").Call(hwnd, uintptr(unsafe.Pointer(&outer)))
	user32.NewProc("GetClientRect").Call(hwnd, uintptr(unsafe.Pointer(&inner)))
	frameW, frameH := int(outer.right-outer.left-inner.right), int(outer.bottom-outer.top-inner.bottom)
	screenW, screenH := int(info.work.right-info.work.left), int(info.work.bottom-info.work.top)
	h := min(960*int(dpi)/96, screenH*96/100-frameH)
	width, height := h*9/16+frameW, h+frameH
	w.SetSize(270*int(dpi)/96, 480*int(dpi)/96, webview2.HintMin)
	user32.NewProc("SetWindowPos").Call(hwnd, 0, uintptr(int(info.work.left)+(screenW-width)/2), uintptr(int(info.work.top)+(screenH-height)/2), uintptr(width), uintptr(height), 0x14)
}

func setIcons(user32 *syscall.LazyDLL, hwnd uintptr) {
	module, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	dpi, _, _ := user32.NewProc("GetDpiForWindow").Call(hwnd)
	for use, metric := range []uintptr{49, 11} { // small icon, big icon
		size, _, _ := user32.NewProc("GetSystemMetricsForDpi").Call(metric, dpi)
		if icon, _, _ := user32.NewProc("LoadImageW").Call(module, 1, 1, size, size, 0); icon != 0 {
			user32.NewProc("SendMessageW").Call(hwnd, 0x80, uintptr(use), icon)
		}
	}
}
