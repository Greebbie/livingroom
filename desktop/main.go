// Command LivingRoom is the desktop app: the core and the shared web UI in one
// window of the system WebView, plus what only a native program can do. The
// page is an ordinary client of the core over loopback HTTP, exactly as in a
// browser; this module only adds the window around it.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Greebbie/livingroom/internal/host"
)

const (
	appName = "LivingRoom"
	appID   = "host.livingroom.app" // also in macos/Info.plist
	quitArg = "--quit"              // used by the Windows installer before it replaces files
)

func main() {
	home, err := host.DefaultHome()
	if err != nil {
		log.Fatal(err)
	}
	s := &shell{home: home}
	s.app = application.New(application.Options{
		Name:        appName,
		Description: "Where your AI lives.",
		Icon:        appIcon,
		Mac:         application.MacOptions{ActivationPolicy: application.ActivationPolicyRegular},
		Windows: application.WindowsOptions{
			DisableQuitOnLastWindowClosed: true,
			WebviewUserDataPath:           filepath.Join(home, "webview"),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               instanceID(home),
			OnSecondInstanceLaunch: s.secondLaunch,
		},
		RawMessageHandler: s.message,
		OnShutdown:        s.shutdown,
	})
	// Still here, so this is the only instance: a second one has handed its
	// arguments over and ended inside New.
	if slices.Contains(os.Args[1:], quitArg) {
		return
	}
	logTo(home)
	s.run()
}

// instanceID is one per data directory, so a scratch copy started with
// LIVINGROOM_HOME never talks to the real one.
func instanceID(home string) string {
	if os.Getenv("LIVINGROOM_HOME") == "" {
		return appID
	}
	h := sha256.Sum256([]byte(home))
	return appID + "." + hex.EncodeToString(h[:6])
}

// logTo keeps one short log file: a GUI program has no terminal to complain to.
func logTo(home string) {
	if os.MkdirAll(home, 0o700) != nil {
		return
	}
	p := filepath.Join(home, "livingroom.log")
	if st, err := os.Stat(p); err == nil && st.Size() > 1<<20 {
		os.Rename(p, p+".1")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	if runtime.GOOS == "windows" {
		log.SetOutput(f) // stderr is not a valid handle in a GUI program
	} else {
		log.SetOutput(io.MultiWriter(os.Stderr, f))
	}
}
