package main

import (
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

// fixFrame stops Windows 11 from rounding the window. Older versions do
// not know the attribute and return an error that means nothing.
func fixFrame(w *application.WebviewWindow) {
	const cornerPreference, doNotRound = 33, 1
	v := uint32(doNotRound)
	if h := w.NativeWindow(); h != nil {
		windows.DwmSetWindowAttribute(windows.HWND(h), cornerPreference, unsafe.Pointer(&v), uint32(unsafe.Sizeof(v)))
	}
}
