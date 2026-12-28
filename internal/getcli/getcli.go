// Package getcli fetches opencode for a machine that has no agent CLI at all.
//
// It is one particular release, from the maker's own page on GitHub or, where that
// cannot be reached, from a mirror of the maker's own npm packages; or a file the
// owner already has. Whichever it is, only the bytes whose checksum stands below are
// ever unpacked. It goes into LivingRoom's folder: nothing on PATH, nothing in the
// system, gone with that folder.
package getcli

import (
	"archive/tar"
	"archive/zip"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Greebbie/livingroom/internal/lang"
)

// Release is one version for one kind of machine.
type Release struct {
	Version string
	Sources []Source // in the order in which they are tried
}

// Source is one archive with the program in it, and where it is.
type Source struct {
	Name    string // the site, for people
	URL     string
	SHA256  string // of the archive
	Size    int64
	Program string // the file in the archive
}

// File is what the archive is called.
func (s Source) File() string { return path.Base(s.URL) }

const (
	version = "2.6.7"
	github  = "https://github.com/anomalyco/opencode/releases/download/v" + version + "/opencode-"
	mirror  = "https://registry.npmmirror.com/@opencode/cli-"
	// Page is where a person can read about it.
	Page = "https://github.com/anomalyco/opencode/releases/tag/v" + version
)

func release(target, program, zipSum string, zipSize int64, tgzSum string, tgzSize int64) Release {
	return Release{version, []Source{
		{"github.com", github + target + ".zip", zipSum, zipSize, program},
		{"npmmirror.com", mirror + target + "/-/cli-" + target + "-" + version + ".tgz", tgzSum, tgzSize, "package/bin/" + program},
	}}
}

// The checksums of the zips are those in SHA256SUMS of the release. Those of the
// npm packages were taken from the files themselves, after comparing them with the
// sha512 registry.npmjs.org has for them; the program inside is the same, to the
// byte, in both. The baseline builds run on every 64-bit Intel processor, the
// others do not.
var releases = map[string]Release{
	"darwin/arm64": release("darwin-arm64", "opencode",
		"d9e33dc8611784f98bfdf290a43fa3cd08c6c3da81e241bea583fe09c728ce51", 113797936, "bf2b1383856fdc248da80b46602680db66fd9f6dc65dc72b74f397792b5daddd", 113754522),
	"darwin/amd64": release("darwin-x64-baseline", "opencode",
		"f903b6fc3554c1531b8425da925681b14f29a489ca35858851731ed85d7754f1", 114055925, "7342ef9c4c8b2c8266ab71262af96cfd3cffab31d491588009a9d2a286718b25", 114002099),
	"windows/amd64": release("windows-x64-baseline", "opencode.exe",
		"3c983d26dba540fd984ba5c49af219ac5dc59067ee45ed3b293e500b6dbd3ea6", 131273531, "c96c8f455e6f76f35f77d25646889222e6a874ed9e4bcf037516d8fc6d9f7478", 131326814),
}

// Here is the release for this machine; Version is "" if there is none.
func Here() Release { return releases[runtime.GOOS+"/"+runtime.GOARCH] }

// Path is where the program is under dir, there or not.
func Path(dir string) string {
	name := "opencode"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(dir, "tools", "opencode", name)
}

// States of a download.
const (
	Idle        = ""
	Downloading = "downloading"
	Checking    = "checking"
	Ready       = "ready"
	Failed      = "failed"
	Stopped     = "stopped"
)

type Progress struct {
	State   string
	Source  string // the site it comes from
	Done    int64
	Size    int64
	Message string // why it failed
}

// Getter does one download at a time.
type Getter struct {
	Dir     string
	Release Release
	Changed func() // the progress is worth showing again

	mu     sync.Mutex
	now    Progress
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func (g *Getter) Progress() Progress { g.mu.Lock(); defer g.mu.Unlock(); return g.now }

func (g *Getter) set(p Progress) {
	g.mu.Lock()
	g.now = p
	g.mu.Unlock()
	if g.Changed != nil {
		g.Changed()
	}
}

// Start begins, or goes on where it stopped. While one is going on it does nothing.
func (g *Getter) Start(ctx context.Context) { g.begin(ctx, g.get) }

// begin does work in the background, unless something is being done already.
func (g *Getter) begin(ctx context.Context, work func(context.Context) error) bool {
	g.mu.Lock()
	if g.cancel != nil {
		g.mu.Unlock()
		return false
	}
	ctx, g.cancel = context.WithCancel(ctx)
	g.now = Progress{State: Downloading, Source: g.now.Source, Size: g.now.Size}
	g.wg.Add(1)
	g.mu.Unlock()
	go func() {
		defer g.wg.Done()
		err := work(ctx)
		stopped := ctx.Err() != nil
		g.mu.Lock()
		g.cancel()
		g.cancel = nil
		p := g.now
		g.mu.Unlock()
		switch {
		case err == nil:
			p.State, p.Done = Ready, p.Size
		case stopped:
			p.State = Stopped
		default:
			p.State, p.Message = Failed, err.Error()
		}
		g.set(p)
	}()
	return true
}

// Stop ends a download; what is there already is kept for the next try.
func (g *Getter) Stop() {
	g.mu.Lock()
	if g.cancel != nil {
		g.cancel()
	}
	g.mu.Unlock()
	g.wg.Wait()
}

const (
	attempts = 8 // at one source, when there is nowhere else to go
	hasty    = 3 // while there is
)

// Which of GitHub's servers answers is a matter of luck, and some are thirty times
// slower than others. So a slow connection is given up for a new one, a few times,
// and goes on where the last stopped.
const slow = 4 << 20 // bytes in hurry

// A site that is blocked often does answer and then sends next to nothing. A
// connection that is any good has brought 64 KB long before eight seconds are over,
// handshakes and the way from GitHub to its file server included; at less than
// 8 KB/s the whole file would take four hours. Nobody should have to watch that.
const alive = 64 << 10 // bytes in soon

var (
	stall = 15 * time.Second // without a byte, or an answer
	hurry = 12 * time.Second
	soon  = 8 * time.Second
	pause = time.Second
)

var (
	errSlow error = lang.Error("连接过慢")
	errCut  error = lang.Error("连接已断开")
	errAway error = lang.Error("无法连接服务器，或传输停滞")
)

func (g *Getter) part(s Source) string {
	name := "opencode-" + g.Release.Version
	if s.Name != g.Release.Sources[0].Name {
		name += "-" + s.Name
	}
	return filepath.Join(g.Dir, "tools", name+".part")
}

// kept is how much there is of the file of s from before.
func (g *Getter) kept(s Source) int64 {
	st, err := os.Stat(g.part(s))
	if err != nil {
		return 0
	}
	return st.Size()
}

func (g *Getter) folder() error {
	if g.Release.Version == "" {
		return lang.Errorf("当前平台暂无可用的 opencode 版本")
	}
	if err := os.MkdirAll(filepath.Dir(Path(g.Dir)), 0o700); err != nil {
		return lang.Errorf("无法创建文件夹：%w", err)
	}
	return nil
}

func (g *Getter) get(ctx context.Context) error {
	if err := g.folder(); err != nil {
		return err
	}
	s, err := g.fetch(ctx)
	if err != nil {
		return err
	}
	g.set(Progress{State: Checking, Source: s.Name, Done: s.Size, Size: s.Size})
	part := g.part(s)
	sum, err := hash(part)
	if err != nil {
		return err
	}
	if sum != s.SHA256 {
		os.Remove(part)
		return lang.Errorf("从 %s 下载的文件未通过校验，已删除", s.Name)
	}
	return g.install(part, s)
}

// install unpacks an archive that has been checked, and clears up.
func (g *Getter) install(archive string, s Source) error {
	if err := unpack(archive, s.Program, Path(g.Dir)); err != nil {
		return lang.Errorf("无法解压这个文件：%w", err)
	}
	os.Remove(archive)
	for _, s := range g.Release.Sources {
		os.Remove(g.part(s))
	}
	return nil
}

// fetch gets the whole archive from one of the sources. The first time round it
// does not put up with a source that is out of reach or slow; if none was any good,
// it takes its time, beginning with the one that was fastest. A download that was
// stopped goes on at the source that got furthest.
func (g *Getter) fetch(ctx context.Context) (Source, error) {
	sources := slices.Clone(g.Release.Sources)
	slices.SortStableFunc(sources, func(a, b Source) int { return cmp.Compare(g.kept(b), g.kept(a)) })
	speed := map[string]float64{}
	var last error
	for _, patient := range []bool{false, true} {
		if patient {
			slices.SortStableFunc(sources, func(a, b Source) int { return cmp.Compare(speed[b.Name], speed[a.Name]) })
		}
		for _, s := range sources {
			tries := hasty
			if patient {
				tries = attempts
			}
			for i := 0; i < tries; i++ {
				rate, err := g.download(ctx, s, patient)
				if err == nil {
					return s, nil
				}
				speed[s.Name] = max(speed[s.Name], rate)
				last = err
				if ctx.Err() != nil {
					return s, err
				}
				if !errors.Is(err, errSlow) && !errors.Is(err, errCut) {
					break
				}
				select {
				case <-ctx.Done():
				case <-time.After(pause):
				}
			}
			var disk *os.PathError
			if errors.As(last, &disk) { // no other site will help with that
				return s, last
			}
		}
	}
	var names []string
	for _, s := range g.Release.Sources {
		names = append(names, s.Name)
	}
	return Source{}, lang.Errorf("下载未完成：%w。请检查能否访问 %s，重试时将继续下载", last, lang.Comma(names))
}

func hash(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// download goes on with the file of s. rate is how fast it was, in bytes a second.
func (g *Getter) download(ctx context.Context, s Source, patient bool) (rate float64, err error) {
	f, err := os.OpenFile(g.part(s), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return 0, lang.Errorf("写入失败：%w", err)
	}
	defer f.Close()
	have, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, err
	}
	if have > s.Size {
		have = 0
	}
	if have == s.Size {
		return 0, nil
	}
	show := func() { g.set(Progress{State: Downloading, Source: s.Name, Done: have, Size: s.Size}) }
	show()
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	quiet := time.AfterFunc(stall, func() { cancel(lang.Errorf("长时间未收到数据")) })
	defer quiet.Stop()
	var got atomic.Int64
	if !patient {
		defer time.AfterFunc(soon, func() {
			if got.Load() < alive {
				cancel(errAway)
			}
		}).Stop()
	}
	req, err := http.NewRequestWithContext(ctx, "GET", s.URL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "LivingRoom")
	req.Header.Set("Accept-Encoding", "identity") // a .tgz must arrive as it is
	if have > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
	}
	// Its own connection, or the next try would get the same slow one again.
	tr := http.DefaultTransport.(*http.Transport).Clone()
	defer tr.CloseIdleConnections()
	res, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		if err = reason(ctx, err); err != errAway {
			err = lang.Errorf("%w：%v", errAway, err)
		}
		return 0, err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusOK:
		have = 0
	case res.StatusCode == http.StatusPartialContent && have > 0:
	default:
		return 0, lang.Errorf("服务器返回 %s", res.Status)
	}
	if err := f.Truncate(have); err != nil {
		return 0, err
	}
	if _, err := f.Seek(have, io.SeekStart); err != nil {
		return 0, err
	}
	begun := time.Now()
	told, since, from := begun, begun, have
	speed := func() float64 { return float64(got.Load()) / max(time.Since(begun).Seconds(), 0.001) }
	buf := make([]byte, 128<<10)
	body := io.LimitReader(res.Body, s.Size-have+1) // one more is wrong already
	for {
		n, err := body.Read(buf)
		if n > 0 {
			quiet.Reset(stall)
			if _, err := f.Write(buf[:n]); err != nil {
				return 0, lang.Errorf("写入失败，请检查磁盘空间：%w", err)
			}
			have += int64(n)
			got.Add(int64(n))
			now := time.Now()
			if now.Sub(told) > 400*time.Millisecond {
				told = now
				show()
			}
			if now.Sub(since) > hurry {
				if !patient && have-from < slow && s.Size-have > slow {
					return speed(), errSlow
				}
				since, from = now, have
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			if errors.Is(context.Cause(ctx), errAway) {
				return speed(), errAway
			}
			return speed(), lang.Errorf("%w：%v", errCut, reason(ctx, err))
		}
	}
	if have < s.Size {
		return speed(), errCut
	}
	return speed(), f.Close()
}

// reason is why a connection ended: ours, if it was us.
func reason(ctx context.Context, err error) error {
	if c := context.Cause(ctx); c != nil {
		return c
	}
	var u *url.Error
	if errors.As(err, &u) { // without the address, which is a page long
		return u.Err
	}
	return err
}

// ErrBusy is the answer to a file while something else is being installed.
var ErrBusy error = lang.Error("正在安装，请等待完成或先停止")

// Take installs from an archive the owner has got some other way. It has to be one
// of those we would have downloaded, to the byte.
func (g *Getter) Take(r io.Reader) error {
	if err := g.folder(); err != nil {
		return err
	}
	var most int64
	var files []string
	for _, s := range g.Release.Sources {
		most, files = max(most, s.Size), append(files, s.File())
	}
	// A copy of our own: what is checked must be what is unpacked.
	f, err := os.CreateTemp(filepath.Join(g.Dir, "tools"), "opencode-*.given")
	if err != nil {
		return lang.Errorf("写入失败：%w", err)
	}
	defer os.Remove(f.Name())
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), io.LimitReader(r, most+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return lang.Errorf("未能完整读取这个文件：%w", err)
	}
	sum := hex.EncodeToString(h.Sum(nil))
	i := slices.IndexFunc(g.Release.Sources, func(s Source) bool { return s.SHA256 == sum })
	if i < 0 {
		return lang.Errorf("未安装：此文件不是经过校验的 opencode %s 压缩包，请使用未经修改的 %s", g.Release.Version, strings.Join(files, " / "))
	}
	s := g.Release.Sources[i]
	done := make(chan error, 1)
	if !g.begin(context.Background(), func(context.Context) error {
		g.set(Progress{State: Checking, Done: s.Size, Size: s.Size})
		err := g.install(f.Name(), s)
		done <- err
		return err
	}) {
		return ErrBusy
	}
	err = <-done
	g.wg.Wait() // until it says so itself
	return err
}

// unpack takes the one program out of the archive, all of it or nothing.
func unpack(archive, name, to string) error {
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	if strings.HasPrefix(name, "package/") { // from npm
		z, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		for t := tar.NewReader(z); ; {
			e, err := t.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			if e.Name == name && e.Typeflag == tar.TypeReg {
				return write(t, to)
			}
		}
	} else {
		st, err := f.Stat()
		if err != nil {
			return err
		}
		z, err := zip.NewReader(f, st.Size())
		if err != nil {
			return err
		}
		for _, e := range z.File {
			if e.Name != name || !e.Mode().IsRegular() {
				continue
			}
			in, err := e.Open()
			if err != nil {
				return err
			}
			defer in.Close()
			return write(in, to)
		}
	}
	return lang.Errorf("缺少 %s", name)
}

func write(in io.Reader, to string) error {
	tmp := to + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, to)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}
