//go:build !windows

package main

import (
	"os"
	"os/exec"
)

func windowsKeys() keyStore { return nil }

// echo turns showing what is typed on or off, where stty can.
func echo(on bool) error {
	arg := "-echo"
	if on {
		arg = "echo"
	}
	cmd := exec.Command("stty", arg)
	cmd.Stdin = os.Stdin
	return cmd.Run()
}
