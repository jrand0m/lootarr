// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/plugin"
)

// ShareCategory is the category of torrents shared with federation peers;
// lootarr never removes them on its own.
const ShareCategory = "lootarr-share"

// defaultKeepSeeding are the categories kept seeding when a client names none.
var defaultKeepSeeding = []string{"lan", ShareCategory}

const (
	minLifecycleInterval = 5 * time.Minute
	minSeedQueueLimit    = time.Hour
	maxCategoryLength    = 64
)

// TorrentLifecycle is automation.torrentLifecycle: how torrents are archived,
// compared with the library and removed from the download clients.
type TorrentLifecycle struct {
	Interval      time.Duration
	CompareRate   int64 // bytes read per second when comparing files
	CompareBudget int64 // bytes compared per run; 0 = no content comparison
	ExportsPerRun int
	Clients       map[domain.ObjectKey]ClientLifecycle
	SeedRules     []SeedRule
}

// ClientLifecycle is the lifecycle of one download client's torrents.
type ClientLifecycle struct {
	AutoRemove      bool
	RemoveRedundant bool // remove repeat downloads the library already holds as well or better
	KeepSeeding     []string
	SeedQueueLimit  SeedQueueLimit
}

// SeedRule is a tracker's minimum seeding: a torrent of the tracker (its
// host or a sub-domain) leaves its client only once it has seeded for Time
// or reached Ratio, whichever is set and comes first.
type SeedRule struct {
	Tracker string // host, lower case
	Time    time.Duration
	Ratio   float64
}

// SeedQueueLimit is how long a finished torrent may wait for a seeding slot
// before it counts as stopped. The zero value follows the client's own limit.
type SeedQueueLimit struct {
	Off   bool
	Fixed time.Duration
}

// ParseSeedQueueLimit reads client, off or a duration of at least 1h.
func ParseSeedQueueLimit(s string) (SeedQueueLimit, error) {
	switch s {
	case "client":
		return SeedQueueLimit{}, nil
	case "off":
		return SeedQueueLimit{Off: true}, nil
	}
	d, _ := time.ParseDuration(s) // 0 when unreadable
	if d < minSeedQueueLimit {
		return SeedQueueLimit{}, fmt.Errorf("must be client, off or a duration of at least 1h, e.g. 48h")
	}
	return SeedQueueLimit{Fixed: d}, nil
}

// String is the text form ParseSeedQueueLimit reads back.
func (l SeedQueueLimit) String() string {
	switch {
	case l.Off:
		return "off"
	case l.Fixed > 0:
		return l.Fixed.String()
	}
	return "client"
}

// Resolve is the limit in effect given the client's own seeding time limit;
// 0 means a queued torrent never counts as stopped.
func (l SeedQueueLimit) Resolve(clientLimit time.Duration) time.Duration {
	switch {
	case l.Off:
		return 0
	case l.Fixed > 0:
		return l.Fixed
	}
	return clientLimit
}

// Effective is the lifecycle of one client: its entry, or the defaults when
// it has none. An empty keep list means the default one, and the share
// category is always kept.
func (t TorrentLifecycle) Effective(client domain.ObjectKey) ClientLifecycle {
	out, ok := t.Clients[client]
	if !ok {
		out = ClientLifecycle{AutoRemove: true, RemoveRedundant: true}
	}
	keep := out.KeepSeeding
	if len(keep) == 0 {
		keep = defaultKeepSeeding
	}
	out.KeepSeeding = slices.Clone(keep)
	if !slices.Contains(out.KeepSeeding, ShareCategory) {
		out.KeepSeeding = append(out.KeepSeeding, ShareCategory)
	}
	return out
}

func torrentLifecycleNode() *Node {
	return obj("Torrent lifecycle: every torrent in a download client is archived with its magnet link, so it can be fetched again after it is gone. Torrents lootarr imported are removed once the client stops seeding them, and torrents lootarr gave up on are removed too; a media file is deleted only when the library holds its own copy, while extras such as samples and text files go with the torrent.",
		Field{Name: "interval", Node: &Node{Kind: KindDuration, Default: "15m", Check: checkLifecycleInterval,
			Doc: "How often the download clients are checked; at least 5m."}},
		Field{Name: "compareRate", Node: &Node{Kind: KindString, Default: "64MiB", Check: checkCompareRate,
			Doc: "Most bytes read per second when a torrent's files are compared with library files of the same size, with a unit such as 64MiB."}},
		Field{Name: "compareBudget", Node: &Node{Kind: KindString, Default: "32GiB", Check: checkCompareBudget,
			Doc: "Most bytes compared in one check, with a unit such as 32GiB; 0 compares no file contents, so files that only match in size wait as checking."}},
		Field{Name: "exportsPerRun", Node: &Node{Kind: KindInt, Default: "100", Check: checkExportsPerRun,
			Doc: "Most torrent files copied from the clients into the archive in one check, from 0 to 1000; the rest follow in later checks."}},
		Field{Name: "seedRules", Node: &Node{Kind: KindList,
			Doc:  "Minimum seeding a tracker asks for (private trackers): a repeat download of that tracker leaves its client only once it has seeded for the time or reached the ratio. A private torrent of a tracker without a rule waits until its client stops it; a public one goes at once.",
			Elem: seedRuleNode()}},
		Field{Name: "clients", Node: &Node{Kind: KindMap,
			Doc:  "Settings per download client, keyed by the client's name in downloadClients; a client without an entry uses the defaults.",
			Elem: clientLifecycleNode()}},
	)
}

func seedRuleNode() *Node {
	return obj("",
		Field{Name: "tracker", Node: &Node{Kind: KindString, Required: true, Check: checkTrackerHost,
			Doc: "Host name of the tracker, for example tracker.example.org; its sub-domains match too."}},
		Field{Name: "time", Node: &Node{Kind: KindDuration,
			Doc: "Seeding time the tracker asks for, for example 72h; leave empty for none."}},
		Field{Name: "ratio", Node: &Node{Kind: KindNumber, Check: nonNegative,
			Doc: "Share ratio the tracker asks for, for example 1.0; leave empty for none."}},
	)
}

func clientLifecycleNode() *Node {
	return obj("",
		Field{Name: "autoRemove", Node: &Node{Kind: KindBool, Default: "true",
			Doc: "Remove imported torrents once the client stops seeding them, and torrents lootarr gave up on; false leaves removal to you."}},
		Field{Name: "removeRedundant", Node: &Node{Kind: KindBool, Default: "true",
			Doc: "Also remove finished downloads lootarr does not need because the library already has the episode, album or movie at the same or a better quality, with their files; only when autoRemove is on too."}},
		Field{Name: "keepSeeding", Node: &Node{Kind: KindList,
			Doc:  "Client categories lootarr never removes on its own; leave empty for lan and lootarr-share. lootarr-share, the category of torrents shared with federation peers, is always kept.",
			Elem: &Node{Kind: KindString, Required: true, Check: checkCategory}}},
		Field{Name: "seedQueueLimit", Node: &Node{Kind: KindString, Default: "client", Check: checkSeedQueueLimit,
			Doc: "How long an imported torrent may wait for a seeding slot before it counts as stopped: client uses the client's own seeding time limit, off never counts waiting as stopped, or a duration of at least 1h such as 48h."}},
	)
}

func checkLifecycleInterval(s string) error {
	if d, _ := time.ParseDuration(s); d < minLifecycleInterval {
		return fmt.Errorf("must be 5m or longer")
	}
	return nil
}

func checkCompareRate(s string) error {
	if n, _ := ParseSize(s); n <= 0 { // 0 when unreadable
		return fmt.Errorf("must be a size above 0 such as 64MiB")
	}
	return nil
}

func checkCompareBudget(s string) error {
	_, err := ParseSize(s)
	return err
}

var checkExportsPerRun = between(0, 1000)

func checkSeedQueueLimit(s string) error {
	_, err := ParseSeedQueueLimit(s)
	return err
}

func checkTrackerHost(s string) error {
	if s == "" || strings.ContainsAny(s, "/: ") {
		return fmt.Errorf("must be a host name such as tracker.example.org, without scheme, port or path")
	}
	return nil
}

func checkCategory(s string) error {
	if utf8.RuneCountInString(s) > maxCategoryLength || strings.Contains(s, "/") {
		return fmt.Errorf("must be a category name of at most 64 characters without /")
	}
	return nil
}

func torrentLifecycleOf(t tree) TorrentLifecycle {
	l, _ := t["automation"].(tree)["torrentLifecycle"].(tree)
	out := TorrentLifecycle{Interval: durOf(l["interval"]), ExportsPerRun: intOf(l["exportsPerRun"]),
		Clients: map[domain.ObjectKey]ClientLifecycle{}}
	out.CompareRate, _ = ParseSize(strOf(l["compareRate"]))     // validated by the schema
	out.CompareBudget, _ = ParseSize(strOf(l["compareBudget"])) // validated by the schema
	clients, _ := l["clients"].(tree)
	for key, v := range clients {
		c := v.(tree)
		limit, _ := ParseSeedQueueLimit(strOf(c["seedQueueLimit"])) // validated by the schema
		out.Clients[domain.ObjectKey(key)] = ClientLifecycle{AutoRemove: boolOf(c["autoRemove"]),
			RemoveRedundant: boolOf(c["removeRedundant"]), KeepSeeding: stringList(c["keepSeeding"]), SeedQueueLimit: limit}
	}
	rules, _ := l["seedRules"].([]any)
	for _, v := range rules {
		r := v.(tree)
		out.SeedRules = append(out.SeedRules, SeedRule{Tracker: strings.ToLower(strOf(r["tracker"])), Time: durOf(r["time"]),
			Ratio: numOf(r["ratio"])})
	}
	return out
}

// lifecycleWarnings name the client entries that match no configured
// download client.
func (c *Config) lifecycleWarnings() []string {
	var out []string
	clients := c.Instances[plugin.KindDownloader.Section()]
	for _, key := range slices.Sorted(maps.Keys(c.TorrentLifecycle.Clients)) {
		if _, ok := clients[key]; !ok {
			path := "automation.torrentLifecycle.clients." + string(key)
			out = append(out, fmt.Sprintf("%s (%s): names no configured download client; the entry has no effect", path, c.locs[path]))
		}
	}
	return out
}
