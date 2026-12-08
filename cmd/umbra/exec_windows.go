//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
)

// replaceProcess runs the program as a child (Windows has no exec) and returns its exit code.
func replaceProcess(path string, argv []string) (int, error) {
	c := exec.Command(path, argv[1:]...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		var x *exec.ExitError
		if errors.As(err, &x) {
			return x.ExitCode(), nil
		}
		return 0, err
	}
	return 0, nil
}
