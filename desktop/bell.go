package main

import "github.com/Greebbie/livingroom/internal/host"

// ring shows one notice of the core as a system notification. Which ones are
// wanted is a setting of each resident, and the core only sends those.
func (s *shell) ring(n host.Notice) {
	// Somebody who has the room in front of them sees it there.
	if s.win.IsVisible() && s.win.IsFocused() {
		return
	}
	go s.notify(n)
}
