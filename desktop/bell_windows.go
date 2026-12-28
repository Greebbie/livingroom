package main

import (
	"log"
	"sync"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
	"golang.org/x/sys/windows"

	"github.com/Greebbie/livingroom/internal/host"
)

// Windows shows a tray icon's balloon as an ordinary notification. That needs
// no registration and no further library; the price is a second icon in the
// tray for as long as it is shown. Clicking the notification does nothing.
// It compiles, but nobody has seen it run on a real Windows machine yet.
var bell sync.Mutex

const bellID = 0x4c52

func (s *shell) startBell() {}

func (s *shell) notify(n host.Notice) {
	bell.Lock() // one at a time
	defer bell.Unlock()
	hwnd := s.win.NativeWindow()
	icon, err := w32.CreateSmallHIconFromImage(trayIcon)
	if hwnd == nil || err != nil {
		log.Print("notifications: ", err)
		return
	}
	d := w32.NOTIFYICONDATA{HWnd: w32.HWND(hwnd), UID: bellID, UFlags: w32.NIF_ICON | w32.NIF_INFO | w32.NIF_TIP, HIcon: icon, DwInfoFlags: w32.NIIF_RESPECT_QUIET_TIME}
	d.CbSize = uint32(unsafe.Sizeof(d))
	put(d.SzTip[:], appName)
	put(d.SzInfoTitle[:], n.Title)
	put(d.SzInfo[:], n.Body)
	if n.Body == "" { // an empty text means no notification at all
		put(d.SzInfo[:], n.Title)
	}
	if !w32.ShellNotifyIcon(w32.NIM_ADD, &d) {
		log.Print("notifications: refused")
		return
	}
	time.Sleep(8 * time.Second)
	w32.ShellNotifyIcon(w32.NIM_DELETE, &d)
}

// put writes s with its final zero, cut if it does not fit.
func put(to []uint16, s string) {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return
	}
	if len(u) > len(to) {
		u = append(u[:len(to)-1], 0)
	}
	copy(to, u)
}
