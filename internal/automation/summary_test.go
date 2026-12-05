package automation

import "testing"

func TestSummaryAddFoldsEveryCount(t *testing.T) {
	s := Summary{Indexers: 1, Failed: 1, Grabbed: "first"}
	s.Add(Summary{Indexers: 2, Failed: 3, TimedOut: 4, Queued: 5, Skipped: 6, Releases: 7, Accepted: 8, Grabbed: "second", Shadowed: "shadow"})
	s.Add(Summary{Shadowed: "later"})
	want := Summary{Indexers: 3, Failed: 4, TimedOut: 4, Queued: 5, Skipped: 6, Releases: 7, Accepted: 8, Grabbed: "first", Shadowed: "shadow"}
	if s.Indexers != want.Indexers || s.Failed != want.Failed || s.TimedOut != want.TimedOut || s.Queued != want.Queued ||
		s.Skipped != want.Skipped || s.Releases != want.Releases || s.Accepted != want.Accepted || s.Grabbed != want.Grabbed || s.Shadowed != want.Shadowed {
		t.Fatalf("%+v", s)
	}
}

func TestSearchedCountsEachSearch(t *testing.T) {
	var s Searched
	s.Add(Summary{Indexers: 2, Failed: 1})
	s.Add(Summary{Indexers: 3, Queued: 2})
	if s.Searches != 2 || s.Indexers != 5 || s.Failed != 1 || s.Queued != 2 {
		t.Fatalf("%+v", s)
	}
}
