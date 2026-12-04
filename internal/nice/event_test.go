package nice

import "testing"

func TestBundleData(t *testing.T) {
	d := BundleData(12, []int{19, 23, 30}, 6, 2, Counts{Searches: 12, Sent: 1, Stored: 11})
	if d.Items != 12 || d.Searches != 6 || d.Indexers != 2 || d.WithoutStored != 12 || d.Sent != 1 || d.Stored != 11 ||
		d.Message != "Seasons 19, 23, 30 · 1 search sent, 11 answered from stored results (12 without)" {
		t.Errorf("%+v", d)
	}
	if d := BundleData(1, []int{4}, 1, 1, Counts{Searches: 1, Sent: 2}); d.Message != "Season 4 · 2 searches sent, 0 answered from stored results (1 without)" {
		t.Errorf("%q", d.Message)
	}
	if d := BundleData(2, nil, 2, 1, Counts{Searches: 2, Stored: 2}); d.Message != "0 searches sent, 2 answered from stored results (2 without)" {
		t.Errorf("%q", d.Message)
	}
}
