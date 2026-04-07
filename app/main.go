package main

import (
	"os"
	"os/exec"
	"path/filepath"
)

// Usage: your_docker.sh run <image> <command> <arg1> <arg2> ...
func main() {
	command := os.Args[3]
	args := os.Args[4:len(os.Args)]

	dir := createChroot()
	defer os.RemoveAll(dir)

	cmd := exec.Command(command, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err := cmd.Run()
	if exitErr, ok := err.(*exec.ExitError); ok {
		os.Exit(exitErr.ExitCode())
	}
}

func createChroot(src string) string {
	dir, err := os.MkdirTemp("/", "chroot")
	if err != nil {
		panic(err)
	}

	dest := filepath.Join(dir, src)
	return dir
}
