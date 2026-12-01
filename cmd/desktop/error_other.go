//go:build !windows

package main

// showErrorDialog — пустая заглушка для не-Windows платформ.
func showErrorDialog(title, msg string) {}
