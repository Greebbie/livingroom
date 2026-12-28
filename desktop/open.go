package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Greebbie/livingroom/internal/lang"
)

// The files of a resident are the owner's: they open in whatever program the
// owner uses for them. What may be opened is narrow, because a resident writes
// into its home too, and opening a program is running it.

// ownFile resolves a path the page asks for. It must exist, links and all, in
// the home of a resident below homes.
func ownFile(homes, p string) (real string, dir bool, err error) {
	if !filepath.IsAbs(p) {
		return "", false, lang.Errorf("这不是居民的文件。")
	}
	base, err := filepath.EvalSymlinks(homes)
	if err != nil {
		return "", false, lang.Errorf("找不到居民的文件夹。")
	}
	real, err = filepath.EvalSymlinks(p)
	if err != nil {
		return "", false, lang.Errorf("这个文件尚不存在。")
	}
	rel, err := filepath.Rel(base, real)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return "", false, lang.Errorf("这不是居民的文件。")
	}
	st, err := os.Stat(real)
	if err != nil {
		return "", false, lang.Errorf("这个文件尚不存在。")
	}
	if st.IsDir() && strings.ContainsRune(rel, filepath.Separator) {
		return "", false, lang.Errorf("只能打开居民自己的文件夹。") // a folder can be a program
	}
	if !st.IsDir() && !st.Mode().IsRegular() {
		return "", false, lang.Errorf("这不是居民的文件。")
	}
	return real, st.IsDir(), nil
}

// openText hands a text file to the program the owner has for its kind.
func (s *shell) openText(p string) error {
	real, dir, err := ownFile(filepath.Join(s.core.home, "residents"), p)
	if err != nil {
		return err
	}
	if ext := strings.ToLower(filepath.Ext(real)); dir || ext != ".md" && ext != ".json" {
		return lang.Errorf("只能打开 .md 和 .json 文件。")
	}
	switch runtime.GOOS {
	case "darwin":
		// Nothing may be registered for .md; the text editor always is.
		if exec.Command("open", real).Run() == nil {
			return nil
		}
		err = exec.Command("open", "-t", real).Run()
	case "windows":
		err = exec.Command("rundll32", "url.dll,FileProtocolHandler", real).Start()
	default:
		err = exec.Command("xdg-open", real).Start()
	}
	if err != nil {
		return lang.Errorf("没有可以打开此文件的应用。请在文件夹中找到它，再选择打开方式。")
	}
	return nil
}

// reveal shows a file in its folder, or a home itself.
func (s *shell) reveal(p string) error {
	real, dir, err := ownFile(filepath.Join(s.core.home, "residents"), p)
	if err != nil {
		return err
	}
	switch {
	case runtime.GOOS != "darwin":
		err = s.app.Env.OpenFileManager(real, !dir)
	case dir: // named, or a folder called something.app would be started
		err = exec.Command("open", "-a", "Finder", real).Run()
	default:
		err = exec.Command("open", "-R", real).Run()
	}
	if err != nil {
		return lang.Errorf("无法打开文件夹。")
	}
	return nil
}
