package main

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func openTerminal(bin string, args []string) error {
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: consoleLine(bin, args), CreationFlags: windows.CREATE_NEW_CONSOLE}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release() // it is the owner's window now
}
