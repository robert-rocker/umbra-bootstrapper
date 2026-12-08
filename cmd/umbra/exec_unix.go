//go:build !windows

package main

import (
	"os"
	"syscall"
)

// replaceProcess runs the program in place of umbra, so signals and the exit code are its own.
func replaceProcess(path string, argv []string) (int, error) {
	return 0, syscall.Exec(path, argv, os.Environ())
}
