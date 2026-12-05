package torznab

import (
	"strings"
	"testing"
)

func TestJackettAllEndpointIsWarnedAbout(t *testing.T) {
	for raw, warned := range map[string]bool{
		"http://jackett:9117/api/v2.0/indexers/all/results/torznab":  true,
		"http://jackett:9117/api/v2.0/indexers/all/results/torznab/": true,
		"https://j.example/jackett/api/v2.0/indexers/ALL/results/":   true,
		"http://jackett:9117/api/v2.0/indexers/all":                  true,
		"http://jackett:9117/api/v2.0/indexers/yts/results/torznab":  false,
		"http://jackett:9117/api/v2.0/indexers/allmovies/results/":   false,
		"http://prowlarr:9696/1/":                                    false,
		"http://host/all/results/torznab":                            false,
		"%zz":                                                        false,
	} {
		if got := jackettAll(raw); (got != "") != warned {
			t.Errorf("%s: %q", raw, got)
		}
	}
	if !strings.Contains(jackettAll("http://j/api/v2.0/indexers/all/results/torznab"), "each Jackett indexer") {
		t.Error("the warning says what to do instead")
	}
	for _, f := range manifest.Settings {
		if f.Key == "url" && (f.Warn == nil || strings.Contains(f.Help, "/all/")) {
			t.Error("the url field must warn and its example must name one indexer")
		}
	}
}
