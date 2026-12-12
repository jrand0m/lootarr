// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package backup

import (
	"encoding/json"
	"strings"
	"testing"
)

var goodSum = strings.Repeat("ab", 32)

func TestManifestRoundTrip(t *testing.T) {
	m := Manifest{Format: 1, Kind: Manual, CreatedAt: at, LootarrVersion: "0.17.0", SchemaVersion: 430, DBBytes: 10, DBSha256: goodSum, RequestedBy: ByUser}
	b, _ := json.Marshal(m)
	if !strings.Contains(string(b), `"dbSha256":"`+goodSum+`"`) || !strings.Contains(string(b), `"requestedBy":"user"`) {
		t.Fatal(string(b))
	}
	got, err := ParseManifest(b)
	if err != nil || got != m {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestManifestValidate(t *testing.T) {
	ok := Manifest{Format: 1, Kind: Scheduled, DBSha256: goodSum}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, k := range []Kind{Manual, PreRestore} {
		m := ok
		m.Kind = k
		if m.Validate() != nil {
			t.Errorf("%s refused", k)
		}
	}
	bad := map[string]Manifest{
		"format 2":  {Format: 2, Kind: Manual, DBSha256: goodSum},
		"format 0":  {Format: 0, Kind: Manual, DBSha256: goodSum},
		"short sum": {Format: 1, Kind: Manual, DBSha256: goodSum[:62]},
		"long sum":  {Format: 1, Kind: Manual, DBSha256: goodSum + "ab"},
		"not hex":   {Format: 1, Kind: Manual, DBSha256: strings.Repeat("zz", 32)},
		"kind":      {Format: 1, Kind: PreMigration, DBSha256: goodSum},
		"no kind":   {Format: 1, DBSha256: goodSum},
	}
	for name, m := range bad {
		if m.Validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := ParseManifest([]byte("{")); err == nil || !strings.Contains(err.Error(), "unreadable") {
		t.Fatalf("junk: %v", err)
	}
}
