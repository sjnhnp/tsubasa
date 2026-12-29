// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	badMTUConfig := filepath.Join(t.TempDir(), "bad-mtu.toml")
	if err := os.WriteFile(badMTUConfig, []byte("tun-mtu = 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		mode string
		args []string
		want string // part of the error, or "" for settings that pass
	}{
		{"client", nil, "-server is required"},
		{"client", []string{"-server", " , , "}, "-server is required"},
		{"client", []string{"-server", "127.0.0.1:15300,127.0.0.1"}, "resolve server"},
		{"client", []string{"-server", "127.0.0.1:15300, [::1]:15301, "}, ""},
		{"client", []string{"-via", "127.0.0.1:15300"}, ""},
		{"client", []string{"-via", "127.0.0.1:15300", "-mtu", "100"}, "MaxWire"},
		{"client", []string{"-via", "127.0.0.1:15300", "-mtu", "115"}, "MaxWire"},
		{"client", []string{"-via", "127.0.0.1:15300", "-mtu", "100", "-tun-mtu", "1200"}, "MaxWire"},
		{"client", []string{"-via", "127.0.0.1:15300", "-mtu", "116"}, ""},
		{"client", []string{"-via", "127.0.0.1:15300", "-tun-mtu", "0"}, "-tun-mtu"},
		{"client", []string{"-via", "127.0.0.1:15300", "-config", badMTUConfig}, "-tun-mtu"},
		{"client", []string{"-server", "127.0.0.1:15300", "-tun-mtu", "0"}, "-tun-mtu"},
		{"client", []string{"-server", "127.0.0.1:15300", "-tun-mtu", "-1"}, "-tun-mtu"},
		{"server", []string{"-tun-mtu", "65536"}, "-tun-mtu"},
		{"server", []string{"-carry-listen", ":15301", "-mtu", "115"}, "MaxWire"},
		{"server", []string{"-carry-listen", ":15301", "-mtu", "116"}, ""},
		{"server", []string{"-carry-listen", ":15301", "-transport", "faketcp", "-mtu", "65507"}, ""},
		{"server", []string{"-carry-listen", ":15301", "-transport", "faketcp", "-mtu", "65508"}, "MaxWire"},
		{"server", []string{"-transport", "faketcp", "-mtu", "65508"}, ""},
		{"server", []string{"-carry-listen", ":15301", "-transport", "faketcp", "-look", "tls"}, "look"},
		{"server", []string{"-transport", "faketcp", "-look", "tls"}, ""},
		{"server", nil, ""},
	} {
		out, err := runCheck(c.mode, c.args...)
		if (err == nil) != (c.want == "") || !strings.Contains(out, c.want) {
			t.Errorf("%s %q: %v, %s; want %q", c.mode, c.args, err, out, c.want)
		}
	}
}
