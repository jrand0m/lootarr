package client

import "testing"

func TestSettingsRequiredAndDefaults(t *testing.T) {
	by := map[string]Field{}
	for _, f := range Settings() {
		by[f.Key] = f
	}
	if !by[KeyURL].Required || by[KeyUsername].Required {
		t.Errorf("required: url %v username %v", by[KeyURL].Required, by[KeyUsername].Required)
	}
	if by[KeyAddPaused].Default != false {
		t.Errorf("addPaused default %v", by[KeyAddPaused].Default)
	}
}
