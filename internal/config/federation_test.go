// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"errors"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

const fedBase = `rootFolders:
  - path: /media/movies
    kind: movie
federation:
  enabled: true
  node:
    id: sa
    name: SA
  peers:
    ee:
      name: EE
      url: https://ee.example.net:8090
      token: tok-ee
      kinds: [movie, music]
`

func fedLoad(yml string, env ...string) (*Config, error) {
	return Load(inputs([]string{"--configFile=/c.yml"}, env, map[string]string{"/c.yml": yml}), plugin.NewRegistry())
}

func TestFederationDefaults(t *testing.T) {
	f := mustLoad(t, inputs(nil, nil, nil)).Federation
	if f.Enabled || f.Mode != "observed-remove" || f.Bootstrap != "all" || f.Node.ID != "" || len(f.Peers) != 0 {
		t.Fatalf("defaults: %+v", f)
	}
	if f.PushDelay != 2*time.Second || f.SyncInterval != 5*time.Minute || f.HintWait != 10*time.Minute ||
		f.SearchesPerHour != 30 || f.AlertAfter != time.Hour {
		t.Fatalf("timings: %+v", f)
	}
	if f.Transfers.StagingDir != "/data/peer-downloads" || f.Transfers.MaxUploads != 2 || f.Transfers.UploadLimit != 0 ||
		f.Transfers.MaxDownloads != 2 {
		t.Fatalf("transfers: %+v", f.Transfers)
	}
}

func TestFederationPeerValuesAndFallbackDefaults(t *testing.T) {
	c, err := fedLoad(fedBase)
	if err != nil {
		t.Fatal(err)
	}
	f := c.Federation
	p := f.Peers["ee"]
	if !f.Enabled || f.Node.ID != "sa" || f.Node.Name != "SA" || p.ID != "ee" || p.Name != "EE" ||
		p.URL != "https://ee.example.net:8090" || p.Token.Value() != "tok-ee" || p.InsecureLan ||
		!slices.Equal(p.Kinds, []domain.MediaKind{domain.KindMovie, domain.KindMusic}) {
		t.Fatalf("peer: %+v", p)
	}
	if want := (PeerFallback{Stalled: "automatic", NotFound: "manual", Held: "automatic", AfterMisses: 3}); p.Fallback != want {
		t.Fatalf("fallback: %+v", p.Fallback)
	}
}

func TestFederationEnvForm(t *testing.T) {
	env := []string{"LOOTARR_FEDERATION_ENABLED=true", "LOOTARR_FEDERATION_NODE_ID=sa",
		"LOOTARR_FEDERATION_PEERS_EE_URL=https://ee.example.net:8090", "LOOTARR_FEDERATION_PEERS_EE_TOKEN=tok",
		"LOOTARR_FEDERATION_PEERS_EE_KINDS_0=movie", "LOOTARR_FEDERATION_PEERS_EE_FALLBACK_WINDOW=01:00-06:00",
		"LOOTARR_FEDERATION_APPLY_MUSIC_TAGS_0=lossless"}
	f := mustLoad(t, inputs(nil, env, nil)).Federation
	p := f.Peers["ee"]
	if !f.Enabled || f.Node.ID != "sa" || p.URL != "https://ee.example.net:8090" || p.Token.Value() != "tok" ||
		!slices.Equal(p.Kinds, []domain.MediaKind{domain.KindMovie}) || p.Fallback.Window != "01:00-06:00" ||
		!slices.Equal(f.Apply[domain.KindMusic], []string{"lossless"}) {
		t.Fatalf("%+v", f)
	}
}

func TestFederationValidation(t *testing.T) {
	two := fedBase + "    ff:\n      url: https://ff.example.net\n      token: tok-ff\n      kinds: [tv]\n"
	cases := []struct{ name, yml, want string }{
		{"bad node id", strings.Replace(fedBase, "id: sa", "id: SA-1", 1), "federation.node.id"},
		{"bad peer key", strings.Replace(fedBase, "    ee:", "    E-E:", 1), "E-E"},
		{"peer is self", strings.Replace(fedBase, "    ee:", "    sa:", 1), "federation.peers.sa"},
		{"bad mode", strings.Replace(fedBase, "enabled: true", "enabled: true\n  mode: both", 1), "federation.mode"},
		{"bad bootstrap", strings.Replace(fedBase, "enabled: true", "enabled: true\n  bootstrap: some", 1), "federation.bootstrap"},
		{"no node id", strings.Replace(fedBase, "    id: sa\n", "", 1), "federation.node.id"},
		{"no peers", strings.Split(fedBase, "  peers:")[0], "federation.peers"},
		{"no url", strings.Replace(fedBase, "      url: https://ee.example.net:8090\n", "", 1), "federation.peers.ee.url"},
		{"no token", strings.Replace(fedBase, "      token: tok-ee\n", "", 1), "federation.peers.ee.token"},
		{"no kinds", strings.Replace(fedBase, "      kinds: [movie, music]\n", "", 1), "federation.peers.ee.kinds"},
		{"same token", strings.Replace(two, "tok-ff", "tok-ee", 1), `peer "ee"`},
		{"unknown kind", strings.Replace(fedBase, "[movie, music]", "[movie, game]", 1), "federation.peers.ee.kinds"},
		{"staging in root", strings.Replace(fedBase, "enabled: true", "enabled: true\n  transfers:\n    stagingDir: /media/movies/inbox", 1), "/media/movies/inbox"},
		{"relative staging", strings.Replace(fedBase, "enabled: true", "enabled: true\n  transfers:\n    stagingDir: peer", 1), "federation.transfers.stagingDir"},
		{"http without lan", strings.Replace(fedBase, "https://ee.example.net:8090", "http://10.0.0.5:8090", 1), "http://10.0.0.5:8090"},
		{"http public host", strings.Replace(fedBase, "https://ee.example.net:8090\n", "http://8.8.8.8:8090\n      insecureLan: true\n", 1), "http://8.8.8.8:8090"},
		{"bad url", strings.Replace(fedBase, "https://ee.example.net:8090", "ftp://x", 1), "federation.peers.ee.url"},
		{"egress", strings.Replace(fedBase, "federation:", "server:\n  egressAllow: [other.example.net]\nfederation:", 1), "ee.example.net"},
		{"push too long", strings.Replace(fedBase, "enabled: true", "enabled: true\n  pushDelay: 6s", 1), "federation.pushDelay"},
		{"zero sync", strings.Replace(fedBase, "enabled: true", "enabled: true\n  syncInterval: 0s", 1), "federation.syncInterval"},
		{"zero searches", strings.Replace(fedBase, "enabled: true", "enabled: true\n  searchesPerHour: 0", 1), "federation.searchesPerHour"},
		{"neg alert", strings.Replace(fedBase, "enabled: true", "enabled: true\n  alertAfter: -1h", 1), "federation.alertAfter"},
		{"bad window", strings.Replace(fedBase, "      kinds:", "      fallback:\n        window: 25:00-06:00\n      kinds:", 1), "federation.peers.ee.fallback.window"},
		{"bad stalled", strings.Replace(fedBase, "      kinds:", "      fallback:\n        stalled: always\n      kinds:", 1), "federation.peers.ee.fallback.stalled"},
		{"bad held", strings.Replace(fedBase, "      kinds:", "      fallback:\n        held: manual\n      kinds:", 1), "federation.peers.ee.fallback.held"},
		{"zero downloads", strings.Replace(fedBase, "enabled: true", "enabled: true\n  transfers:\n    maxDownloads: 0", 1), "federation.transfers.maxDownloads"},
		{"movie tags", strings.Replace(fedBase, "enabled: true", "enabled: true\n  apply:\n    movie:\n      tags: [x]", 1), "movie"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := fedLoad(tc.yml)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestFederationOffMeansNoRequirements(t *testing.T) {
	if _, err := fedLoad("federation:\n  enabled: false\n"); err != nil {
		t.Fatal(err)
	}
}

func TestFederationAcceptsValidShapes(t *testing.T) {
	ok := map[string]string{
		"tv and music tags": strings.Replace(fedBase, "enabled: true", "enabled: true\n  apply:\n    tv:\n      tags: [a]\n    music:\n      tags: [b]", 1),
		"staging beside":    strings.Replace(fedBase, "enabled: true", "enabled: true\n  transfers:\n    stagingDir: /media/peer", 1),
		"egress matches":    strings.Replace(fedBase, "federation:", "server:\n  egressAllow: [\"*.example.net\"]\nfederation:", 1),
		"lan http":          strings.Replace(fedBase, "https://ee.example.net:8090\n", "http://172.16.9.5:8090\n      insecureLan: true\n", 1),
		"window":            strings.Replace(fedBase, "      kinds:", "      fallback:\n        window: \"22:00-06:00\"\n      kinds:", 1),
	}
	for name, yml := range ok {
		if _, err := fedLoad(yml); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestFederationInsecureLanResolvesNames(t *testing.T) {
	old := resolveHost
	defer func() { resolveHost = old }()
	resolveHost = func(h string) ([]net.IP, error) {
		switch h {
		case "ee.lan":
			return []net.IP{net.ParseIP("10.1.2.3")}, nil
		case "pub.example":
			return []net.IP{net.ParseIP("8.8.8.8")}, nil
		}
		return nil, errors.New("no such host")
	}
	mk := func(host string) string {
		return strings.Replace(fedBase, "https://ee.example.net:8090\n", "http://"+host+":8090\n      insecureLan: true\n", 1)
	}
	if _, err := fedLoad(mk("ee.lan")); err != nil {
		t.Fatalf("private name: %v", err)
	}
	for _, h := range []string{"pub.example", "gone.example"} {
		if _, err := fedLoad(mk(h)); err == nil || !strings.Contains(err.Error(), h) {
			t.Errorf("%s accepted: %v", h, err)
		}
	}
}

func TestFederationIsLiveAndReportsNodeChange(t *testing.T) {
	if !Live("federation") {
		t.Fatal("federation must be a live section")
	}
	a, err := fedLoad(fedBase)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := fedLoad(strings.Replace(fedBase, "tok-ee", "tok-new", 1))
	boot, live := Diff(a, b)
	if len(boot) != 0 || !slices.Equal(live, []string{"federation"}) {
		t.Fatalf("token change: %v %v", boot, live)
	}
	if a.Federation.NodeChanged(b.Federation) {
		t.Fatal("same node id reported as changed")
	}
	c, _ := fedLoad(strings.Replace(fedBase, "id: sa", "id: xx", 1))
	if !a.Federation.NodeChanged(c.Federation) {
		t.Fatal("changed node id not reported")
	}
	if c.Federation.NodeChanged(Federation{}) {
		t.Fatal("first enable is not a change")
	}
}

func TestFederationExportWritesTokenAsReference(t *testing.T) {
	c, err := fedLoad(fedBase)
	if err != nil {
		t.Fatal(err)
	}
	y := string(c.ExportYAML(ExportOptions{}))
	if !strings.Contains(y, "${env:LOOTARR_SECRET_FEDERATION_PEERS_EE_TOKEN}") || strings.Contains(y, "tok-ee") {
		t.Fatalf("export:\n%s", y)
	}
	ref := strings.Replace(fedBase, "token: tok-ee", "token: ${env:EE_TOKEN}", 1)
	c, err = fedLoad(ref, "EE_TOKEN=tok-ee")
	if err != nil {
		t.Fatal(err)
	}
	if y := string(c.ExportYAML(ExportOptions{})); !strings.Contains(y, "${env:EE_TOKEN}") || strings.Contains(y, "tok-ee") {
		t.Fatalf("export:\n%s", y)
	}
}

func TestFederationInJSONSchemaAndReference(t *testing.T) {
	s := NewSchema(plugin.NewRegistry())
	js := string(s.JSONSchema())
	for _, want := range []string{`"federation"`, `"pushDelay"`, `"insecureLan"`, `"stagingDir"`, `"observed-remove"`} {
		if !strings.Contains(js, want) {
			t.Errorf("JSON schema lacks %s", want)
		}
	}
	rows := s.Reference().Rows
	for _, key := range []string{"federation.enabled", "federation.node.id", "federation.peers.<name>.token",
		"federation.peers.<name>.fallback.window", "federation.transfers.stagingDir", "federation.apply.<name>.tags.<n>"} {
		row := rowByKey(t, rows, key)
		if !row.Live || strings.TrimSpace(row.Doc) == "" {
			t.Errorf("%s: live=%v doc=%q", key, row.Live, row.Doc)
		}
	}
	if !rowByKey(t, rows, "federation.peers.<name>.token").Secret {
		t.Error("token is not a secret row")
	}
}

func TestFederationDurationBounds(t *testing.T) {
	for _, ok := range []string{"1ns", "5s"} {
		if err := positiveDuration(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	if err := checkPushDelay("5s"); err != nil {
		t.Errorf("the longest push delay is 5s: %v", err)
	}
	if err := checkPushDelay("5000000001ns"); err == nil {
		t.Error("a push delay just over 5s was accepted")
	}
	for _, bad := range []string{"0s", "-1s", "soon"} {
		if err := positiveDuration(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestFederationCrossChecksLeaveAMissingOrMalformedPeerAddressToTheLeafChecks(t *testing.T) {
	for _, addr := range []string{"", "http://%zz", "https:///x"} {
		c := &Config{Federation: Federation{Peers: map[string]FederationPeer{"ee": {ID: "ee", URL: addr}}}}
		c.Server.EgressAllow = []string{"other.example.net"}
		if errs := c.federationErrors(); len(errs) != 0 {
			t.Errorf("%q: %v", addr, errs)
		}
	}
}

func TestAHostThatResolvesToNothingIsNotPrivate(t *testing.T) {
	old := resolveHost
	defer func() { resolveHost = old }()
	resolveHost = func(string) ([]net.IP, error) { return nil, nil }
	if privateHost("nowhere.example") {
		t.Fatal("a name without addresses is private")
	}
}
