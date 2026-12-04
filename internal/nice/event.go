package nice

import (
	"fmt"
	"strings"

	"github.com/jrand0m/lootarr/internal/domain"
)

// BundleData describes a bundle that ran: items asked for, the seasons they
// belong to (TV), the searches run on indexers indexers and the counts.
func BundleData(items int, seasons []int, searches, indexers int, c Counts) domain.SearchBundledData {
	d := domain.SearchBundledData{Items: items, Seasons: seasons, Searches: searches, Indexers: indexers,
		WithoutStored: c.Searches, Sent: c.Sent, Stored: c.Stored}
	d.Message = message(d)
	return d
}

func message(d domain.SearchBundledData) string {
	var parts []string
	if len(d.Seasons) > 0 {
		nums := make([]string, len(d.Seasons))
		for i, n := range d.Seasons {
			nums[i] = fmt.Sprint(n)
		}
		parts = append(parts, plural(len(d.Seasons), "Season", "Seasons")+" "+strings.Join(nums, ", "))
	}
	parts = append(parts, fmt.Sprintf("%d %s sent, %d answered from stored results (%d without)",
		d.Sent, plural(d.Sent, "search", "searches"), d.Stored, d.WithoutStored))
	return strings.Join(parts, " · ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
