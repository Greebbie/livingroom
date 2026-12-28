package host

import (
	"github.com/Greebbie/livingroom/internal/lang"
)

// AppSettings are about the app and not about a resident.
type AppSettings struct {
	Language string `json:"language"` // "zh", "en", or "" for the one of the computer
	InUse    string `json:"in_use"`
	Home     string `json:"home"`
	Version  string `json:"version"`
}

func (h *Host) Settings() AppSettings {
	return AppSettings{lang.Choice(h.home), lang.Now(), h.home, Version}
}

// SetLanguage counts at once and for everybody who is looking. What is already
// in the mailbox stays as it was written.
func (h *Host) SetLanguage(choice string) (AppSettings, error) {
	if !lang.Known(choice) {
		return AppSettings{}, bad("不支持此语言：%q。", choice)
	}
	if err := lang.Choose(h.home, choice); err != nil {
		return AppSettings{}, err
	}
	lang.Use(h.home, h.cfg.System)
	h.hub.publish(Change{Type: "settings"})
	return h.Settings(), nil
}
