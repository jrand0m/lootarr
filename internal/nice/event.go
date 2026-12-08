// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package nice

import (
	"fmt"
	"slices"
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
		label := "Seasons "
		if len(d.Seasons) == 1 {
			label = "Season "
		}
		parts = append(parts, label+strings.Join(nums, ", "))
	}
	sent := fmt.Sprintf("%d searches sent", d.Sent)
	if d.Sent == 1 {
		sent = "1 search sent"
	}
	parts = append(parts, fmt.Sprintf("%s, %d answered from stored results (%d without)", sent, d.Stored, d.WithoutStored))
	return strings.Join(parts, " · ")
}

// MonitoringChange reports a monitoring change the user made by hand (the
// only change that starts a bundled search).
func MonitoringChange(ev domain.Event, data domain.ItemEventData) bool {
	return ev.Type == domain.EvItemUpdated && ev.Actor == "user" &&
		(slices.Contains(data.Changed, "monitored") || slices.Contains(data.Changed, "monitoring"))
}
