// Command icons makes every icon of the desktop app from one resident's head,
// drawn by the code that draws the room (ui/js/animals.js, through draw.html).
// Run it from the desktop directory; the results are committed. With -draw it
// first takes the head again, which needs Chrome or Edge ($CHROME, or the usual
// place on a Mac). The .icns files need macOS (iconutil).
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/tc-hib/winres"
)

const src = "tools/icons/"

// The colours are from docs/DESIGN.md §2.5.
var (
	ink       = color.NRGBA{0x22, 0x1c, 0x2b, 255}
	paper     = color.NRGBA{0xf4, 0xec, 0xdc, 255}
	fold      = color.NRGBA{0xcd, 0xbf, 0xa6, 255}
	vermilion = color.NRGBA{0xe2, 0x51, 0x3a, 255}
)

// take photographs draw.html, once per picture.
func take() {
	chrome := os.Getenv("CHROME")
	if chrome == "" {
		chrome = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
	}
	web := httptest.NewServer(http.FileServer(http.Dir("..")))
	defer web.Close()
	for name, query := range map[string]string{"head.png": "", "cut.png": "?ground=0", "plain.png": "?ground=0&hat=0"} {
		profile, err := os.MkdirTemp("", "icons")
		check(err)
		out, err := filepath.Abs(src + name)
		check(err)
		b, err := exec.Command(chrome, "--headless=new", "--user-data-dir="+profile, "--no-first-run", "--hide-scrollbars", "--force-device-scale-factor=1",
			"--default-background-color=00000000", "--window-size=832,832", "--virtual-time-budget=3000", "--screenshot="+out,
			web.URL+"/desktop/tools/icons/draw.html"+query).CombinedOutput()
		os.RemoveAll(profile)
		if err != nil {
			log.Fatalf("%v\n%s", err, b)
		}
	}
}

func load(name string) *image.NRGBA {
	f, err := os.Open(src + name)
	check(err)
	defer f.Close()
	im, err := png.Decode(f)
	check(err)
	out := image.NewNRGBA(image.Rect(0, 0, im.Bounds().Dx(), im.Bounds().Dy()))
	draw.Draw(out, out.Bounds(), im, im.Bounds().Min, draw.Src)
	return out
}

func over(dst *image.NRGBA, im image.Image, x, y int) {
	draw.Draw(dst, im.Bounds().Add(image.Pt(x, y)), im, im.Bounds().Min, draw.Over)
}

// shape fills what in says is inside; everything is drawn large and shrunk, so
// the edge needs no smoothing here.
func shape(dst *image.NRGBA, c color.NRGBA, in func(x, y float64) bool) {
	for y := range dst.Bounds().Dy() {
		for x := range dst.Bounds().Dx() {
			if in(float64(x), float64(y)) {
				dst.SetNRGBA(x, y, c)
			}
		}
	}
}

func disc(cx, cy, r float64) func(x, y float64) bool {
	return func(x, y float64) bool { return math.Hypot(x-cx, y-cy) <= r }
}

// round is a rounded square, as macOS has its icons.
func round(at, size, r float64) func(x, y float64) bool {
	return func(x, y float64) bool {
		cx, cy := min(max(x, at+r), at+size-r), min(max(y, at+r), at+size-r)
		return x >= at && y >= at && x < at+size && y < at+size && math.Hypot(x-cx, y-cy) <= r
	}
}

// appIcon keeps the usual macOS margin: 832 of 1024.
func appIcon(head *image.NRGBA) *image.NRGBA {
	im := image.NewNRGBA(image.Rect(0, 0, 1024, 1024))
	shape(im, ink, round(96, 832, 186))
	inside := round(112, 800, 170)
	for y := range 832 {
		for x := range 832 {
			if inside(float64(x+96), float64(y+96)) {
				im.SetNRGBA(x+96, y+96, head.NRGBAAt(x, y))
			}
		}
	}
	return im
}

// document is a sheet of paper with the head on it.
func document(cut *image.NRGBA) *image.NRGBA {
	im := image.NewNRGBA(image.Rect(0, 0, 1024, 1024))
	const l, t, r, b, c, w = 144.0, 44.0, 880.0, 980.0, 190.0, 26.0 // edges, corner, line
	sheet := func(in float64) func(x, y float64) bool {
		return func(x, y float64) bool {
			return x >= l+in && x < r-in && y >= t+in && y < b-in && (x-(r-c))-(y-t) <= -in*0.4
		}
	}
	shape(im, ink, sheet(0))
	shape(im, paper, sheet(w))
	shape(im, ink, func(x, y float64) bool { return x >= r-c-w && y <= t+c+w && sheet(0)(x, y) })
	shape(im, fold, func(x, y float64) bool { return x >= r-c && y <= t+c && sheet(w)(x, y) })
	over(im, shrink(cut, 640), 192, 314)
	shape(im, ink, func(x, y float64) bool { return x >= l && x < r && y >= b-w && y < b })
	return im
}

// template is the menu bar picture. macOS takes only its opacity, so the ink
// stays and the coat is left open.
func template(plain *image.NRGBA) *image.NRGBA {
	im := image.NewNRGBA(plain.Bounds())
	for y := range im.Bounds().Dy() {
		for x := range im.Bounds().Dx() {
			p := plain.NRGBAAt(x, y)
			light := (299*float64(p.R) + 587*float64(p.G) + 114*float64(p.B)) / 1000
			im.SetNRGBA(x, y, color.NRGBA{0, 0, 0, uint8(float64(p.A) * min(max((150-light)/90, 0), 1))})
		}
	}
	return shrink(im, 44)
}

// tray is the head in colour, with the vermilion dot when something waits.
func tray(cut *image.NRGBA, size int, waiting bool) *image.NRGBA {
	im := image.NewNRGBA(cut.Bounds())
	over(im, cut, 0, 0)
	if waiting {
		shape(im, ink, disc(632, 200, 200))
		shape(im, vermilion, disc(632, 200, 160))
	}
	return shrink(im, size)
}

// shrink averages boxes, so uneven sizes stay even in tone.
func shrink(big *image.NRGBA, size int) *image.NRGBA {
	n := big.Bounds().Dx()
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			var r, g, b, a, c int
			for j := y * n / size; j < max((y+1)*n/size, y*n/size+1); j++ {
				for i := x * n / size; i < max((x+1)*n/size, x*n/size+1); i++ {
					p := big.NRGBAAt(i, j)
					r, g, b, a, c = r+int(p.R)*int(p.A), g+int(p.G)*int(p.A), b+int(p.B)*int(p.A), a+int(p.A), c+1
				}
			}
			if a > 0 {
				out.SetNRGBA(x, y, color.NRGBA{uint8(r / a), uint8(g / a), uint8(b / a), uint8(a / c)})
			}
		}
	}
	return out
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func save(path string, im image.Image) {
	f, err := os.Create(path)
	check(err)
	check(png.Encode(f, im))
	check(f.Close())
}

func ico(path string, big *image.NRGBA) {
	var all []image.Image
	for _, s := range []int{16, 24, 32, 48, 64, 256} {
		all = append(all, shrink(big, s))
	}
	icon, err := winres.NewIconFromImages(all)
	check(err)
	f, err := os.Create(path)
	check(err)
	check(icon.SaveICO(f))
	check(f.Close())
}

func icns(path string, big *image.NRGBA) {
	if _, err := exec.LookPath("iconutil"); err != nil {
		fmt.Println("no iconutil here, left as it was:", path)
		return
	}
	tmp, err := os.MkdirTemp("", "icons")
	check(err)
	defer os.RemoveAll(tmp)
	set := filepath.Join(tmp, "a.iconset")
	check(os.Mkdir(set, 0o755))
	for _, s := range []int{16, 32, 128, 256, 512} {
		save(filepath.Join(set, fmt.Sprintf("icon_%dx%d.png", s, s)), shrink(big, s))
		save(filepath.Join(set, fmt.Sprintf("icon_%dx%d@2x.png", s, s)), shrink(big, 2*s))
	}
	out, err := exec.Command("iconutil", "-c", "icns", "-o", path, set).CombinedOutput()
	if err != nil {
		log.Fatal(string(out))
	}
}

func main() {
	again := flag.Bool("draw", false, "take the head from ui/js/animals.js again")
	flag.Parse()
	if *again {
		take()
	}
	head, cut, plain := load("head.png"), load("cut.png"), load("plain.png")
	save("assets/app.png", shrink(appIcon(head), 256))
	save("assets/tray-template.png", template(plain))
	save("assets/tray-lit.png", tray(cut, 44, true))
	save("assets/tray.png", tray(cut, 32, false))
	save("assets/tray-waiting.png", tray(cut, 32, true))
	icns("macos/app.icns", appIcon(head))
	icns("macos/resident.icns", document(cut))
	ico("windows/app.ico", head) // Windows icons have no margin
	ico("windows/resident.ico", document(cut))
}
