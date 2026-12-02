package definition

import (
	"encoding/json"
	"testing"
)

func TestPrivacyDeclared(t *testing.T) {
	for name, tc := range map[string]struct {
		extra    string
		declared bool
		privacy  Privacy
	}{
		"declared public":  {"privacy: public\n", true, Public},
		"declared private": {"privacy: private\n", true, Private},
		"undeclared":       {"", false, Public},
	} {
		t.Run(name, func(t *testing.T) {
			d := mustParse(t, tc.extra+jsonDef)
			if d.PrivacyDeclared != tc.declared || d.Privacy != tc.privacy {
				t.Fatalf("declared %v privacy %q", d.PrivacyDeclared, d.Privacy)
			}
		})
	}
}

func TestPrivacyDeclaredStaysOutOfJSON(t *testing.T) {
	b, _ := json.Marshal(Definition{PrivacyDeclared: true})
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	for k := range m {
		if k == "PrivacyDeclared" || k == "privacyDeclared" {
			t.Fatalf("leaked: %s", b)
		}
	}
}
