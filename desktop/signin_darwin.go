package main

import (
	"os"
	"os/exec"
)

func openTerminal(bin string, args []string) error {
	script, err := writeScript(signInScript(bin, args, os.Getenv("PATH")))
	if err != nil {
		return err
	}
	if err := exec.Command("open", "-a", "Terminal", script).Run(); err != nil {
		os.Remove(script)
		return err
	}
	return nil
}
