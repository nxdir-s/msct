//go:build !windows

package main

// useConsole does nothing outside Windows: a program started from a
// terminal writes to it already.
func useConsole() {}
