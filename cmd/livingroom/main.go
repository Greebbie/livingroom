// Command livingroom is the whole product in one file: the service, a way to
// open its window, and tools for resident files.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/Greebbie/livingroom/internal/api"
	"github.com/Greebbie/livingroom/internal/host"
	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/service"
)

const usage = `LivingRoom %s

  livingroom serve [-addr 127.0.0.1:4317]      启动后台服务和界面
  livingroom open  [-addr 127.0.0.1:4317]      打开窗口，必要时启动服务
  livingroom movein <文件夹或 .resident> [选项] 通过命令行入住，-h 查看选项
  livingroom pack check  <文件夹或 .resident>   检查内容和可迁移的部分
  livingroom pack build  <文件夹> [输出文件]    打包为 .resident
  livingroom pack export [-memory] [-folder] <居民 id> [输出位置]
                                               导出 .resident，或 <名称>-export 文件夹

数据目录可通过环境变量 LIVINGROOM_HOME 指定。
`

func main() {
	log.SetFlags(log.LstdFlags)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdin, os.Stdout); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "livingroom:", err)
			os.Exit(1)
		}
	}
}

func run(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	home, err := host.DefaultHome()
	if err != nil {
		return err
	}
	lang.Use(home, lang.System())
	if len(args) == 0 {
		fmt.Fprint(out, lang.Sprintf(usage, host.Version))
		return nil
	}
	switch args[0] {
	case "serve", "open":
		fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
		addr := fs.String("addr", service.DefaultAddr, lang.T("监听地址，仅限本机"))
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if args[0] == "serve" {
			return serve(ctx, home, *addr, out, nil)
		}
		if base, ok := reach(home); ok {
			fmt.Fprintln(out, lang.T("服务已在运行。如需批准或确认，请打开服务启动时显示的地址；从此处打开的窗口只能查看和发送消息。"))
			return openWindow(base + "/")
		}
		return serve(ctx, home, *addr, out, openWindow)
	case "movein":
		return movein(ctx, home, args[1:], in, out)
	case "pack":
		return packCmd(home, args[1:], out)
	case "version":
		fmt.Fprintln(out, host.Version)
		return nil
	case "help", "-h", "--help":
		fmt.Fprint(out, lang.Sprintf(usage, host.Version))
		return nil
	}
	return lang.Errorf("未知命令：%s\n\n%s", args[0], lang.Sprintf(usage, host.Version))
}

// serve runs until ctx ends. ready is called with the page's address once the
// port is open.
//
// The address in the terminal carries a code that works once; the page trades
// it for the token that decisions need. When it has been used, a new one is
// printed for the next window. A log file is not a terminal: whoever reads it
// is not necessarily the owner, so nothing goes there.
func serve(ctx context.Context, home, addr string, out io.Writer, ready func(string) error) error {
	return service.Serve(ctx, home, addr, func(base string, gate *api.Gate) {
		fmt.Fprintln(out, lang.T("LivingRoom 地址："), base)
		show := func() {
			fmt.Fprintf(out, lang.T("请在浏览器中打开（此地址仅可使用一次）：%s/#k=%s\n"), base, gate.Code())
		}
		if f, ok := out.(*os.File); ok {
			if st, err := f.Stat(); err != nil || st.Mode().IsRegular() {
				show = func() {}
				fmt.Fprintln(out, lang.T("输出已重定向到文件，因此未显示可用于批准和确认的地址。"))
			}
		}
		gate.OnUsed(show)
		if ready == nil {
			show()
		} else if err := ready(base + "/#k=" + gate.Code()); err != nil {
			fmt.Fprintln(out, err)
			show()
		}
	})
}

var (
	newServer = service.NewServer
	reach     = service.Reach
)

// openWindow uses an installed Edge or Chrome in app mode, or else the default
// browser.
func openWindow(url string) error {
	for _, b := range browsers() {
		p := b
		if !filepath.IsAbs(b) {
			var err error
			if p, err = exec.LookPath(b); err != nil {
				continue
			}
		} else if _, err := os.Stat(b); err != nil {
			continue
		}
		return start(p, "--app="+url, "--window-size=576,604")
	}
	switch runtime.GOOS {
	case "windows":
		return start("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		return start("open", url)
	}
	return start("xdg-open", url)
}

func start(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return lang.Errorf("无法打开窗口（%w），请在浏览器中打开上面的地址", err)
	}
	return cmd.Process.Release()
}

func browsers() []string {
	switch runtime.GOOS {
	case "windows":
		var out []string
		for _, rel := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`} {
			for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
				if d := os.Getenv(env); d != "" {
					out = append(out, filepath.Join(d, rel))
				}
			}
		}
		return out
	case "darwin":
		return []string{"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"}
	}
	return []string{"microsoft-edge", "google-chrome", "chromium", "chromium-browser"}
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
