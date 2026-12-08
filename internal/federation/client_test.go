// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package federation

import (
	"errors"
	"net"
	"testing"

	"github.com/jrand0m/lootarr/internal/config"
)

func lookupFixed(ips ...string) func(string) ([]net.IP, error) {
	return func(host string) ([]net.IP, error) {
		if len(ips) == 0 {
			return nil, errors.New("no such host")
		}
		var out []net.IP
		for _, s := range ips {
			out = append(out, net.ParseIP(s))
		}
		return out, nil
	}
}

func TestPeerAddressesMustBeHTTPSUnlessInsecureLanOnAPrivateHost(t *testing.T) {
	for _, c := range []struct {
		url    string
		lan    bool
		lookup []string
		ok     bool
	}{
		{"https://ee.example.net:8090", false, nil, true},
		{"https://ee.example.net:8090/", true, nil, true},
		{"http://10.0.0.5:8090", false, nil, false},
		{"http://10.0.0.5:8090", true, nil, true},
		{"http://127.0.0.1:8090", true, nil, true},
		{"http://[::1]:8090", true, nil, true},
		{"http://203.0.113.9:8090", true, nil, false},
		{"http://nas.lan:8090", true, []string{"172.16.9.20"}, true},
		{"http://nas.lan:8090", true, []string{"172.16.9.20", "203.0.113.9"}, false},
		{"http://nas.lan:8090", true, nil, false},
		{"ftp://10.0.0.5", true, nil, false},
		{"https://", false, nil, false},
		{"::nonsense", false, nil, false},
	} {
		base, err := peerBase(config.FederationPeer{URL: c.url, InsecureLan: c.lan}, lookupFixed(c.lookup...))
		if (err == nil) != c.ok {
			t.Errorf("%s lan=%v lookup=%v: %v", c.url, c.lan, c.lookup, err)
		}
		if err == nil && base[len(base)-1] == '/' {
			t.Errorf("%s: base %q keeps a trailing slash", c.url, base)
		}
	}
}
