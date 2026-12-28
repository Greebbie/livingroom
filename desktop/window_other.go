//go:build !windows && !darwin

package main

import "github.com/wailsapp/wails/v3/pkg/application"

func fixFrame(*application.WebviewWindow) {}
