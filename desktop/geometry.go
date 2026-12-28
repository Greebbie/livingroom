package main

// The window is as tall as the page asks. The room stays where the user put it
// and the sheet opens below; near the bottom of the screen the room has to
// move up for that, and comes back when the sheet closes.

const (
	width       = 576
	roomHeight  = 168
	tallHeight  = 324 // “加高房间”
	sheetHeight = 436
	maxHeight   = tallHeight + sheetHeight
)

// paper is --paper in ui/style.css: what the window shows before the page has painted.
var paper = [3]uint8{0xf4, 0xec, 0xdc}

type rect struct{ x, y, w, h int }

// place returns the top edge for a window of height h whose room belongs at
// roomY, and how far that is above roomY.
func place(work rect, roomY, h int) (y, lift int) {
	y = roomY
	if over := y + h - (work.y + work.h); over > 0 {
		y = max(work.y, y-over)
	}
	return y, roomY - y
}

// gone reports whether no screen shows the room any more. An empty list means
// that nobody has counted the screens yet: Wails does so while the app starts,
// and until then the saved place is as good as any.
func gone(screens []rect, x, y int) bool { return len(screens) > 0 && !visible(screens, x, y) }

// visible reports whether enough of the room's upper band is on one of the
// screens to grab it.
func visible(screens []rect, x, y int) bool {
	for _, s := range screens {
		if x+width-80 >= s.x && x+80 <= s.x+s.w && y >= s.y-4 && y+40 <= s.y+s.h {
			return true
		}
	}
	return false
}
