//go:build !darwin && !windows

package lang

func system() string { return fromEnv() }
