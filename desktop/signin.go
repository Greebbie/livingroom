package main

import (
	"os"
	"os/exec"
	"strings"

	"github.com/Greebbie/livingroom/internal/host"
	"github.com/Greebbie/livingroom/internal/lang"
)

// Signing in is between the owner and the CLI. All we do is open a terminal in
// which the CLI's own login command already runs; what happens there we do not
// see. The page names the executor, never a command.
func (s *shell) signIn(executor string) error {
	bin, args, err := loginOf(executor)
	if err != nil {
		return err
	}
	if err := openTerminal(bin, args); err != nil {
		return lang.Errorf("无法打开终端。请手动打开终端并运行 %s", strings.Join(host.SignIn(executor), " "))
	}
	return nil
}

// loginOf finds the program the way the residents' runs do: on the PATH that
// userpath has put together.
func loginOf(executor string) (bin string, args []string, err error) {
	command := host.SignIn(executor)
	if len(command) == 0 {
		return "", nil, lang.Errorf("未知的运行引擎：%s", executor)
	}
	if bin, err = exec.LookPath(command[0]); err != nil {
		return "", nil, lang.Errorf("未找到 %s", command[0])
	}
	return bin, command[1:], nil
}

// signInScript is what the macOS Terminal is given. It takes itself away first;
// the shell has it open by then.
func signInScript(bin string, args []string, path string) string {
	line := []string{quoted(bin)}
	for _, a := range args {
		line = append(line, quoted(a))
	}
	return "#!/bin/sh\nrm -f -- \"$0\"\nexport PATH=" + quoted(path) + "\ncd\nclear\n" +
		strings.Join(line, " ") + "\necho\necho " + quoted(lang.T("登录完成后，请关闭此窗口并返回 LivingRoom。")) + "\n"
}

// quoted is s as one word of a POSIX shell.
func quoted(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// writeScript puts the script where Terminal can start it.
func writeScript(text string) (string, error) {
	f, err := os.CreateTemp("", "livingroom-sign-in-*.command")
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(text)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(f.Name(), 0o700)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return f.Name(), err
}

// consoleLine is the command line for a Windows console that stays open when
// the login is done. cmd takes the outer quotes away and leaves the inner ones.
func consoleLine(bin string, args []string) string {
	return `cmd.exe /k ""` + bin + `" ` + strings.Join(args, " ") + `"`
}
