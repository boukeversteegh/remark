//go:build !windows

package main

import "os/exec"

func monHideCommand(cmd *exec.Cmd) {}
