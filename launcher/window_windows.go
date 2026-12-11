package main

import (
	"path/filepath"
	"runtime"
	"time"

	webview2 "github.com/jchv/go-webview2"
)

// openWindow shows the installer in its own native window (Microsoft WebView2) so the taskbar
// button is Kiing's Court itself, with its own icon, and can be pinned. Returns false if
// WebView2 is not available, so the caller can fall back to an Edge app window.
func openWindow(url string) bool {
	ok := make(chan bool, 1)
	go func() {
		runtime.LockOSThread()
		defer func() {
			if r := recover(); r != nil {
				logf("webview panic: %v", r)
				select {
				case ok <- false:
				default:
				}
			}
		}()
		w := webview2.NewWithOptions(webview2.WebViewOptions{
			AutoFocus: true,
			DataPath:  filepath.Join(dataDir(), "webview"),
			WindowOptions: webview2.WindowOptions{
				Title: "Kiing's Court GameCube Edition", Width: 1240, Height: 820, IconId: 1, Center: true,
			},
		})
		if w == nil {
			ok <- false
			return
		}
		ok <- true
		defer w.Destroy()
		w.Bind("kcQuit", func() { w.Terminate() })
		w.Navigate(url)
		w.Run()
		lifeMu.Lock()
		byeAt = time.Now().Add(-10 * time.Second)
		lifeMu.Unlock()
	}()
	return <-ok
}
