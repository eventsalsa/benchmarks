package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	wd, err := os.Getwd()
	if err != nil {
		fatal(err)
	}
	root, err := findRoot(wd)
	if err != nil {
		fatal(err)
	}
	// #nosec G204 -- buf is invoked with fixed arguments rooted at the discovered module directory.
	cmd := exec.Command("buf", "generate",
		"--template", filepath.Join(root, "buf.gen.yaml"),
		filepath.Join(root, "contracts", "protos"),
	)
	cmd.Dir = root
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fatal(err)
	}
}

func findRoot(start string) (string, error) {
	dir := start
	for {
		if _, err := os.Stat(filepath.Join(dir, "buf.gen.yaml")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("buf.gen.yaml not found from %s", start)
		}
		dir = parent
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
