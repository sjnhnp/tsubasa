// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package main

import (
	"os"
	"os/exec"
	"testing"
)

// Run -check as the server does before a reload, in a process of its own.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "-check" {
		main()
		return
	}
	os.Exit(m.Run())
}

func runCheck(mode string, args ...string) (string, error) {
	args = append([]string{"-check", "-mode", mode, "-tun-addr", "10.9.0.2/24"}, args...)
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), "TSUBASA_PASSWORD=test", "TSUBASA_VIA_PASSWORD=relay", "TSUBASA_CARRY_PASSWORD=carry")
	out, err := cmd.CombinedOutput()
	return string(out), err
}
