package fold

import "testing"

func TestAccents(t *testing.T) {
	for in, want := range map[string]string{
		"Björk": "Bjork", "Amélie": "Amelie", "Søren Ærø": "Soren Aero", "Straße": "Strasse",
		"Łódź": "Lodz", "Þór": "Thor", "plain": "plain", "日本語": "日本語", "": "",
	} {
		if got := Accents(in); got != want {
			t.Errorf("Accents(%q) = %q, want %q", in, got, want)
		}
	}
}
