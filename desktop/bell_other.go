//go:build !windows && !darwin

package main

import "github.com/Greebbie/livingroom/internal/host"

func (s *shell) startBell()         {}
func (s *shell) notify(host.Notice) {}
