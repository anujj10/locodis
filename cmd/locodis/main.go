package main

import (
	"fmt"
	"os"
	"strings"

	"locodis/internal/daemon"
)

func main() {
	cmd := "start"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	if isVersionFlag(cmd) {
		fmt.Println(version)
		return
	}

	var err error
	switch cmd {
	case "start":
		err = daemon.Start()
	case "stop":
		err = daemon.Stop()
	case "version":
		fmt.Println(version)
		return
	default:
		err = fmt.Errorf("unknown command %q", cmd)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func isVersionFlag(arg string) bool {
	switch strings.TrimSpace(arg) {
	case "-v", "--version":
		return true
	default:
		return false
	}
}
