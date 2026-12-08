package platform

import (
	"os"
	"os/exec"
	"runtime"
)

// LiveProbe reads real host OS properties.
type LiveProbe struct{}

func (LiveProbe) GOOS() string                   { return runtime.GOOS }
func (LiveProbe) GOARCH() string                 { return runtime.GOARCH }
func (LiveProbe) Getenv(key string) string       { return os.Getenv(key) }
func (LiveProbe) ReadFile(p string) ([]byte, error) { return os.ReadFile(p) }
func (LiveProbe) UserHomeDir() (string, error)   { return os.UserHomeDir() }

func (LiveProbe) DirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func (LiveProbe) LookPath(cmd string) bool {
	_, err := exec.LookPath(cmd)
	return err == nil
}
