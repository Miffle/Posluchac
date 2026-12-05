//go:build !windows

package main

func getAutoStartEnabled() bool {
	return false
}

func setAutoStartEnabled(enabled bool) error {
	return nil
}
