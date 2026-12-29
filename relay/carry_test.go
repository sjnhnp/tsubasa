// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package relay

import (
	"testing"

	"github.com/AFK-in-RL/tsubasa/crypto"
)

func TestConfigValidateCarried(t *testing.T) {
	psk := make([]byte, crypto.PSKSize)
	last := &Carried{PSK: make([]byte, crypto.PSKSize)}
	last.PSK[0] = 1 // the chain's key is not the server's
	for _, c := range []struct {
		name    string
		cfg     Config
		wantErr bool
	}{
		{"default mtu", Config{PSK: psk, MaxWire: 1452}, false},
		{"zero mtu uses default", Config{PSK: psk}, false},
		{"smallest valid mtu", Config{PSK: psk, MaxWire: 116}, false},
		{"too small for inner frag", Config{PSK: psk, MaxWire: 115}, true},
		{"negative derived tun mtu", Config{PSK: psk, MaxWire: 100}, true},
		{"outer hop options stripped", Config{PSK: psk, MaxWire: 116, FEC: FECConfig{Enabled: true}, Look: "quic", Transport: "faketcp"}, false},
		{"server peers only", Config{Peers: []Peer{{Name: "alice", PSK: psk}}, MaxWire: 1452, Carried: last}, false},
		{"server peers only too small", Config{Peers: []Peer{{Name: "alice", PSK: psk}}, MaxWire: 115, Carried: last}, true},
		{"last hop is UDP", Config{PSK: psk, MaxWire: 65508, Transport: "faketcp", Carried: last}, true},
		{"last hop cannot take TLS", Config{PSK: psk, MaxWire: 1452, Transport: "faketcp", Look: "tls", Carried: last}, true},
	} {
		err := c.cfg.ValidateCarried()
		if (err != nil) != c.wantErr {
			t.Errorf("%s: ValidateCarried() = %v, wantErr=%v", c.name, err, c.wantErr)
		}
	}
}
