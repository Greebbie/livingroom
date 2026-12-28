package getcli

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const programText = "program"

var program = strings.Repeat(programText, 100_000)

func zipped() []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	f, _ := z.CreateHeader(&zip.FileHeader{Name: "opencode"}) // stored, so that it has some size
	f.Write([]byte(program))
	z.Close()
	return b.Bytes()
}

func tarred() []byte {
	var b bytes.Buffer
	z, _ := gzip.NewWriterLevel(&b, gzip.NoCompression)
	t := tar.NewWriter(z)
	for name, text := range map[string]string{"package/package.json": "{}", "package/bin/opencode": program} {
		t.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(text))})
		t.Write([]byte(text))
	}
	t.Close()
	z.Close()
	return b.Bytes()
}

// site serves one archive and remembers what it was asked for.
type site struct {
	*httptest.Server
	file   []byte
	first  func(http.ResponseWriter, *http.Request) bool // true: it has answered already
	mu     sync.Mutex
	ranges []string
}

func (s *site) asked() []string { s.mu.Lock(); defer s.mu.Unlock(); return s.ranges }

func serve(t *testing.T, file []byte, first func(http.ResponseWriter, *http.Request) bool) *site {
	s := &site{file: file, first: first}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.ranges = append(s.ranges, r.Header.Get("Range"))
		s.mu.Unlock()
		if s.first == nil || !s.first(w, r) {
			http.ServeContent(w, r, "x", time.Time{}, bytes.NewReader(s.file))
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *site) source(name, program string) Source {
	sum := sha256.Sum256(s.file)
	return Source{name, s.URL + "/" + name, hex.EncodeToString(sum[:]), int64(len(s.file)), program}
}

func quickly(t *testing.T) {
	was := []time.Duration{stall, hurry, soon, pause}
	stall, hurry, soon, pause = 2*time.Second, time.Second, 200*time.Millisecond, 0
	t.Cleanup(func() { stall, hurry, soon, pause = was[0], was[1], was[2], was[3] })
}

func run(g *Getter) Progress { g.Start(context.Background()); g.wg.Wait(); return g.Progress() }

// only says that the program is there and nothing else.
func only(t *testing.T, g *Getter) {
	t.Helper()
	if b, err := os.ReadFile(Path(g.Dir)); err != nil || string(b) != program {
		t.Fatal(len(b), err)
	}
	left(t, g, "opencode")
}

func left(t *testing.T, g *Getter, want ...string) {
	t.Helper()
	es, _ := os.ReadDir(filepath.Join(g.Dir, "tools"))
	var have []string
	for _, e := range es {
		have = append(have, e.Name())
	}
	if strings.Join(have, " ") != strings.Join(want, " ") {
		t.Fatal(have, "instead of", want)
	}
}

func TestDownload(t *testing.T) {
	quickly(t)
	cut := true
	a := serve(t, zipped(), nil)
	a.first = func(w http.ResponseWriter, r *http.Request) bool {
		if !cut { // the line goes down half way, once
			return false
		}
		cut = false
		w.Header().Set("Content-Length", "700000")
		w.Write(a.file[:300_000])
		return true
	}
	g := &Getter{Dir: t.TempDir(), Release: Release{"1.0.0", []Source{a.source("github.com", "opencode")}}}
	if p := run(g); p.State != Ready || len(a.asked()) != 2 || a.asked()[1] != "bytes=300000-" {
		t.Fatal(p, a.asked())
	}
	only(t, g)
	// Nobody there, then somebody: the press after the first one goes on.
	was := g.Release.Sources[0].URL
	g.Release.Sources[0].URL = "http://127.0.0.1:1"
	if p := run(g); p.State != Failed || !strings.Contains(p.Message, "github.com") {
		t.Fatal(p)
	}
	g.Release.Sources[0].URL = was
	// Not what the maker published: nothing is kept, the old one stays.
	g.Release.Sources[0].SHA256 = strings.Repeat("0", 64)
	if p := run(g); p.State != Failed || !strings.Contains(p.Message, "未通过校验") {
		t.Fatal(p)
	}
	only(t, g)
}

func TestSecondSource(t *testing.T) {
	quickly(t)
	for name, first := range map[string]func(http.ResponseWriter, *http.Request) bool{
		"refuses": func(w http.ResponseWriter, _ *http.Request) bool { w.WriteHeader(http.StatusForbidden); return true },
		"is silent": func(_ http.ResponseWriter, r *http.Request) bool {
			<-r.Context().Done()
			return true
		},
		"sends next to nothing": func(w http.ResponseWriter, r *http.Request) bool {
			w.Header().Set("Content-Length", "700000")
			for r.Context().Err() == nil {
				w.Write([]byte("x"))
				w.(http.Flusher).Flush()
				time.Sleep(5 * time.Millisecond)
			}
			return true
		},
	} {
		t.Run(name, func(t *testing.T) {
			a, b := serve(t, zipped(), first), serve(t, tarred(), nil)
			var from []string
			g := &Getter{Dir: t.TempDir(), Release: Release{"1.0.0", []Source{a.source("github.com", "opencode"), b.source("npmmirror.com", "package/bin/opencode")}}}
			g.Changed = func() {
				if s := g.Progress().Source; len(from) == 0 || from[len(from)-1] != s {
					from = append(from, s)
				}
			}
			begun := time.Now()
			if p := run(g); p.State != Ready || p.Source != "npmmirror.com" || p.Size != int64(len(b.file)) {
				t.Fatal(p)
			}
			if strings.Join(from, " ") != "github.com npmmirror.com" || len(a.asked()) != 1 || time.Since(begun) > stall {
				t.Fatal(from, a.asked(), time.Since(begun))
			}
			only(t, g)
		})
	}
}

// Nothing is installed from the mirror either unless it is the very file.
func TestSecondSourceIsChecked(t *testing.T) {
	quickly(t)
	b := serve(t, tarred(), nil)
	bad := b.source("npmmirror.com", "package/bin/opencode")
	b.file = bytes.Replace(b.file, []byte(programText), []byte("PROGRAM"), 1)
	g := &Getter{Dir: t.TempDir(), Release: Release{"1.0.0", []Source{{"github.com", "http://127.0.0.1:1/a", bad.SHA256, bad.Size, "opencode"}, bad}}}
	if p := run(g); p.State != Failed || !strings.Contains(p.Message, "npmmirror.com") || !strings.Contains(p.Message, "未通过校验") {
		t.Fatal(p)
	}
	if _, err := os.Stat(Path(g.Dir)); err == nil {
		t.Fatal("installed")
	}
}

// Stopped at the second source, it goes on there.
func TestStopAndGoOn(t *testing.T) {
	quickly(t)
	half, slowly := make(chan bool), true
	b := serve(t, tarred(), nil)
	b.first = func(w http.ResponseWriter, r *http.Request) bool {
		if !slowly {
			return false
		}
		slowly = false
		w.Header().Set("Content-Length", "700000")
		w.Write(b.file[:300_000])
		w.(http.Flusher).Flush()
		close(half)
		<-r.Context().Done()
		return true
	}
	a := serve(t, zipped(), func(w http.ResponseWriter, _ *http.Request) bool { w.WriteHeader(404); return true })
	g := &Getter{Dir: t.TempDir(), Release: Release{"1.0.0", []Source{a.source("github.com", "opencode"), b.source("npmmirror.com", "package/bin/opencode")}}}
	g.Start(context.Background())
	<-half
	for g.kept(g.Release.Sources[1]) < 300_000 {
		time.Sleep(time.Millisecond)
	}
	g.Stop()
	if p := g.Progress(); p.State != Stopped {
		t.Fatal(p)
	}
	if p := run(g); p.State != Ready || len(a.asked()) != 1 || b.asked()[1] != "bytes=300000-" {
		t.Fatal(p, a.asked(), b.asked())
	}
	only(t, g)
}

func TestFileOfTheOwner(t *testing.T) {
	a, b := serve(t, zipped(), nil), serve(t, tarred(), nil)
	for _, file := range [][]byte{a.file, b.file} {
		g := &Getter{Dir: t.TempDir(), Release: Release{"1.0.0", []Source{a.source("github.com", "opencode"), b.source("npmmirror.com", "package/bin/opencode")}}}
		for _, bad := range [][]byte{nil, file[:1000], append(bytes.Clone(file), 0), bytes.Replace(file, []byte(programText), []byte("PROGRAM"), 1)} {
			if err := g.Take(bytes.NewReader(bad)); err == nil || !strings.Contains(err.Error(), "github.com") || g.Progress().State != Idle {
				t.Fatal(err, g.Progress()) // the name of the file is that of the site here
			}
			left(t, g, "opencode")
			if _, err := os.Stat(Path(g.Dir)); err == nil {
				t.Fatal("installed")
			}
		}
		if err := g.Take(bytes.NewReader(file)); err != nil || g.Progress().State != Ready {
			t.Fatal(err, g.Progress())
		}
		only(t, g)
	}
	if len(a.asked())+len(b.asked()) > 0 {
		t.Fatal("no network is needed for that")
	}
}

func TestEveryReleaseHasTwoSources(t *testing.T) {
	seen := map[string]bool{}
	for on, r := range releases {
		if len(r.Sources) != 2 {
			t.Fatal(on)
		}
		for _, s := range r.Sources {
			if b, err := hex.DecodeString(s.SHA256); err != nil || len(b) != 32 || seen[s.SHA256] || s.Size < 100<<20 || !strings.HasPrefix(s.URL, "https://") {
				t.Error(on, s)
			}
			seen[s.SHA256] = true
		}
	}
}
