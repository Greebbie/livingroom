package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Greebbie/livingroom/internal/lang"
)

//go:embed assets/app.png
var appIcon []byte

//go:embed assets/tray-template.png
var trayTemplate []byte

//go:embed assets/tray-lit.png
var trayLit []byte

//go:embed assets/tray.png
var trayIcon []byte

//go:embed assets/tray-waiting.png
var trayWaiting []byte

// tray is the menu bar item on macOS and the notification icon on Windows.
type tray struct {
	s    *shell
	item *application.SystemTray
	lit  *application.SystemTray // macOS only: stands in for item while something waits
	menu *application.Menu

	pause, top, login *application.MenuItem
	language          map[string]*application.MenuItem // by choice
	words             []func()
	shown             string // what the item shows now, to change it only when needed
}

func (s *shell) makeTray() {
	t := &s.tray
	t.s = s
	t.menu = s.app.NewMenu()
	// add keeps the label in the language in use, see speak.
	add := func(it *application.MenuItem, label string) *application.MenuItem {
		t.words = append(t.words, func() { it.SetLabel(lang.T(label)) })
		return it
	}
	add(t.menu.Add(""), "打开房间").OnClick(func(*application.Context) { s.show() })
	t.pause = t.menu.Add(lang.T("全部休息")).OnClick(func(*application.Context) { go s.pauseAll() })
	t.menu.AddSeparator()
	t.top = add(t.menu.AddCheckbox("", s.prefs.get().OnTop), "窗口置顶").OnClick(func(c *application.Context) {
		on := c.ClickedMenuItem().Checked()
		s.win.SetAlwaysOnTop(on)
		s.prefs.update(func(p *prefValues) { p.OnTop = on })
	})
	add(t.menu.AddCheckbox("", s.prefs.get().Tall), "加高房间").OnClick(func(c *application.Context) { s.setTall(c.ClickedMenuItem().Checked()) })
	t.login = add(t.menu.AddCheckbox("", false), "登录时打开").OnClick(func(c *application.Context) { s.setLogin(c.ClickedMenuItem().Checked()) })
	// Named in both languages, for whoever cannot read the one in use.
	sub, choice := t.menu.AddSubmenu("语言 / Language"), lang.Choice(s.home)
	t.language = map[string]*application.MenuItem{
		"":           add(sub.AddRadio("", choice == ""), "跟随系统"),
		lang.Chinese: sub.AddRadio("中文", choice == lang.Chinese),
		lang.English: sub.AddRadio("English", choice == lang.English),
	}
	for name, it := range t.language {
		it.OnClick(func(*application.Context) { go s.setLanguage(name) })
	}
	t.menu.AddSeparator()
	add(t.menu.Add(""), "退出 LivingRoom").OnClick(func(*application.Context) { s.app.Quit() })

	for _, say := range t.words {
		say()
	}

	t.item = s.app.SystemTray.New()
	if runtime.GOOS == "darwin" {
		// A template, so macOS colours it for the menu bar. An item that has had
		// one treats every later picture as one, so the red dot needs its own,
		// see started.
		t.item.SetTemplateIcon(trayTemplate)
	} else {
		t.item.SetIcon(trayIcon)
		t.item.OnClick(s.show)
	}
	t.item.SetTooltip(appName)
	t.item.SetMenu(t.menu)
}

// started adds the second item. Wails starts everything made before Run at once,
// and two menu bar items doing so crash it now and then (v3.2.0, a map without
// a lock).
func (t *tray) started() {
	go func() {
		on, err := t.s.app.Autostart.IsEnabled()
		if err != nil {
			log.Print("autostart: ", err)
		}
		application.InvokeAsync(func() { t.login.SetChecked(on) })
	}()
	if runtime.GOOS != "darwin" {
		return
	}
	t.lit = t.s.app.SystemTray.New().SetIcon(trayLit).SetMenu(t.menu)
	t.lit.Hide()
	t.refresh()
}

// refresh makes the item say what the room says. Like everything that touches
// the menu it does so on the main thread: Update frees the native items and makes
// new ones, and a label set elsewhere at that moment ends the program. A change
// of language does both.
func (t *tray) refresh() {
	if t.item != nil {
		application.InvokeAsync(t.paint)
	}
}

func (t *tray) paint() {
	st := t.s.current()
	n, resting := waiting(st), allResting(st) && !anyTimed(st)
	now := fmt.Sprint(lang.Now(), n, resting, len(st.Residents) > 0)
	if now == t.shown {
		return
	}
	t.shown = now
	if resting {
		t.pause.SetLabel(lang.T("全部唤醒"))
	} else {
		t.pause.SetLabel(lang.T("全部休息"))
	}
	t.pause.SetEnabled(len(st.Residents) > 0)
	t.menu.Update()

	// The mark is part of the picture and never widens the item: macOS hides
	// items that do not fit, and this one matters most when it is marked.
	if t.lit != nil {
		if n > 0 {
			t.item.Hide()
			t.lit.Show()
		} else {
			t.lit.Hide()
			t.item.Show()
		}
		return
	}
	if n > 0 {
		t.item.SetTooltip(lang.Sprintf("%s · %d 项待处理", appName, n))
		t.item.SetIcon(trayWaiting)
	} else {
		t.item.SetTooltip(appName)
		t.item.SetIcon(trayIcon)
	}
}

func (s *shell) setLanguage(choice string) {
	b, _ := json.Marshal(map[string]string{"language": choice})
	if _, _, err := s.core.call("PATCH", "/api/settings", "application/json", b); err != nil {
		s.app.Dialog.Error().SetTitle(appName).SetMessage(lang.T("更改失败：") + err.Error()).Show()
	}
}

// speak follows the language of the core, wherever it was changed: in the tray,
// on the page, or in a service this window is only attached to.
func (s *shell) speak(name string) {
	choice := lang.Choice(s.home)
	if now := name + "/" + choice; name == "" || s.said.Swap(now) == now {
		return
	}
	lang.Set(name)
	application.InvokeAsync(func() {
		for _, say := range s.tray.words {
			say()
		}
		for name, it := range s.tray.language {
			it.SetChecked(name == choice)
		}
		s.tray.menu.Update()
		if runtime.GOOS == "darwin" {
			s.makeAppMenu()
		}
	})
}

func (s *shell) setLogin(on bool) {
	var err error
	if on {
		err = s.app.Autostart.Enable()
	} else {
		err = s.app.Autostart.Disable()
	}
	if err != nil {
		log.Print("autostart: ", err)
		s.app.Dialog.Error().SetTitle(appName).SetMessage(lang.T("更改失败：") + err.Error()).Show()
	}
	if now, err := s.app.Autostart.IsEnabled(); err == nil {
		application.InvokeAsync(func() { s.tray.login.SetChecked(now) })
	}
}

// makeAppMenu gives macOS its menu bar. Without an Edit menu there is no
// Cmd-C and Cmd-V in the page.
func (s *shell) makeAppMenu() {
	m := s.app.NewMenu()
	m.AddRole(application.AppMenu)
	m.AddRole(application.EditMenu)
	w := m.AddSubmenu(lang.T("窗口"))
	w.Add(lang.T("收起房间")).SetAccelerator("CmdOrCtrl+W").OnClick(func(*application.Context) { s.hide() })
	w.Add(lang.T("打开房间")).SetAccelerator("CmdOrCtrl+0").OnClick(func(*application.Context) { s.show() })
	for role, label := range map[application.Role]string{
		application.EditMenu: lang.T("编辑"), application.Undo: lang.T("撤销"), application.Redo: lang.T("重做"),
		application.Cut: lang.T("剪切"), application.Copy: lang.T("拷贝"), application.Paste: lang.T("粘贴"),
		application.PasteAndMatchStyle: lang.T("粘贴并匹配样式"), application.Delete: lang.T("删除"), application.SelectAll: lang.T("全选"),
		application.SpeechMenu: lang.T("语音"), application.StartSpeaking: lang.T("开始朗读"), application.StopSpeaking: lang.T("停止朗读"),
		application.About: lang.T("关于 ") + appName, application.ServicesMenu: lang.T("服务"), application.Hide: lang.T("隐藏 ") + appName,
		application.HideOthers: lang.T("隐藏其他"), application.UnHide: lang.T("全部显示"), application.Quit: lang.T("退出 ") + appName,
	} {
		if it := m.FindByRole(role); it != nil {
			it.SetLabel(label)
		}
	}
	s.app.Menu.SetApplicationMenu(m)
}
