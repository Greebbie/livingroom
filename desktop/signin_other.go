//go:build !windows && !darwin

package main

import "errors"

func openTerminal(string, []string) error { return errors.New("no terminal known") }
