// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package config

import (
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jrand0m/lootarr/internal/daywindow"
	"github.com/jrand0m/lootarr/internal/domain"
	"github.com/jrand0m/lootarr/internal/httpx"
)

// Federation is the federation section: sharing wanted lists with other
// lootarr instances.
type Federation struct {
	Enabled         bool
	Node            FederationNode
	Mode            string // observed-remove | grow-only
	Bootstrap       string // all | new
	PushDelay       time.Duration
	SyncInterval    time.Duration
	HintWait        time.Duration
	SearchesPerHour int
	AlertAfter      time.Duration
	// Apply narrows what is applied per kind: kind → tags (tv and music only).
	Apply     map[domain.MediaKind][]string
	Transfers FederationTransfers
	Peers     map[string]FederationPeer
}

// FederationNode names this instance.
type FederationNode struct {
	ID   string
	Name string
}

// FederationTransfers are the file transfer settings.
type FederationTransfers struct {
	StagingDir   string // never empty: defaults to <data.dir>/peer-downloads
	MaxUploads   int
	UploadLimit  int64 // bytes/s served in total; 0 = unlimited
	MaxDownloads int   // most peer transfers running at once on this node
}

// FederationPeer is one peers entry.
type FederationPeer struct {
	ID          string
	Name        string
	URL         string
	Token       Secret
	Kinds       []domain.MediaKind
	InsecureLan bool
	Fallback    PeerFallback
}

// PeerFallback says when a download is fetched from this peer instead.
type PeerFallback struct {
	Stalled       string // off | automatic | manual
	NotFound      string // off | automatic | manual
	Held          string // off | automatic: fetch wanted units the peer holds
	AfterMisses   int
	DownloadLimit int64  // bytes/s; 0 = unlimited
	Window        string // "HH:MM-HH:MM" local time, "" = always
}

// NodeChanged reports that a different node id replaces a known one; the
// stored identity is permanent, so the caller turns federation off and
// reports it.
func (f Federation) NodeChanged(prev Federation) bool {
	return prev.Node.ID != "" && prev.Node.ID != f.Node.ID
}

const (
	fedPushDelayMax = 5 * time.Second
)

var (
	fedPolicies = []string{"off", "automatic", "manual"}
	fedHeld     = []string{"off", "automatic"}
	fedKinds    = []string{string(domain.KindMovie), string(domain.KindTV), string(domain.KindMusic), string(domain.KindBook)}
	// resolveHost looks up a peer host name for the insecureLan check.
	resolveHost = net.LookupIP
)

func federationNode() *Node {
	return obj("Shared wanted lists with other lootarr instances; off until enabled.",
		Field{Name: "enabled", Node: &Node{Kind: KindBool, Default: "false",
			Doc: "Turn federation on; nothing runs while it is off. Needs node.id and at least one peer."}},
		Field{Name: "node", Node: obj("This instance as its peers see it.",
			Field{Name: "id", Node: &Node{Kind: KindString, Check: checkNodeID,
				Doc: "Short stable id of this instance (lower-case letters and digits, starting with a letter); fixed after the first enable, so keep it for good."}},
			Field{Name: "name", Node: &Node{Kind: KindString, Doc: "Name shown for this instance in history and the web UI."}},
		)},
		Field{Name: "mode", Node: enum("observed-remove", "How removals travel: observed-remove shares removals, grow-only only ever adds.", "observed-remove", "grow-only")},
		Field{Name: "bootstrap", Node: enum("all", "What a newly connected peer receives: all shares the whole wanted list, new only items added from now on.", "all", "new")},
		Field{Name: "pushDelay", Node: &Node{Kind: KindDuration, Default: "2s", Check: checkPushDelay,
			Doc: "How long changes are gathered before they are sent to peers; up to 5s."}},
		Field{Name: "syncInterval", Node: &Node{Kind: KindDuration, Default: "5m", Check: positiveDuration,
			Doc: "How often each peer is compared in full to catch anything a push missed."}},
		Field{Name: "hintWait", Node: &Node{Kind: KindDuration, Default: "10m", Check: positiveDuration,
			Doc: "How long a replicated item waits for a peer's hint about where it was found before lootarr searches for it."}},
		Field{Name: "searchesPerHour", Node: &Node{Kind: KindInt, Default: "30", Check: positiveInt,
			Doc: "Most first searches per hour for items replicated from peers."}},
		Field{Name: "alertAfter", Node: &Node{Kind: KindDuration, Default: "1h", Check: positiveDuration,
			Doc: "How long a peer may stay unreachable before its health shows as failing."}},
		Field{Name: "apply", Node: &Node{Kind: KindMap,
			Doc: "Narrow what is applied from peers, one entry per kind (tv or music); a kind without an entry applies everything.",
			Elem: obj("", Field{Name: "tags", Node: &Node{Kind: KindList,
				Doc:  "Apply only replicated items carrying one of these tags; leave empty to apply every item of the kind.",
				Elem: &Node{Kind: KindString}}})}},
		Field{Name: "transfers", Node: obj("Fetching files from peers and serving files to them.",
			Field{Name: "stagingDir", Node: &Node{Kind: KindString, Check: checkOptionalAbsPath,
				Doc: "Folder files fetched from peers land in before import; leave empty to use peer-downloads inside the data folder. It must not lie inside a root folder."}},
			Field{Name: "maxUploads", Node: &Node{Kind: KindInt, Default: "2", Check: positiveInt,
				Doc: "Most files served to peers at the same time."}},
			Field{Name: "uploadLimit", Node: &Node{Kind: KindInt, Default: "0", Check: nonNegative,
				Doc: "Most bytes per second served to all peers together; 0 means no limit."}},
			Field{Name: "maxDownloads", Node: &Node{Kind: KindInt, Default: "2", Check: positiveInt,
				Doc: "Most transfers from peers running at the same time; the others wait in line. A transfer also waits while the staging folder lacks room for it."}},
		)},
		Field{Name: "peers", Node: &Node{Kind: KindMap,
			Doc:  "One entry per peer, keyed by the peer's own node id.",
			Elem: peerNode()}},
	)
}

func peerNode() *Node {
	return obj("",
		Field{Name: "name", Node: &Node{Kind: KindString, Doc: "Name shown for this peer."}},
		Field{Name: "url", Node: &Node{Kind: KindString, Check: checkHTTPURL,
			Doc: "Address of the peer's lootarr, https unless insecureLan allows http inside a private network."}},
		Field{Name: "token", Node: &Node{Kind: KindSecret,
			Doc: "Shared secret both instances use for each other; the same value on both nodes and different for every peer."}},
		Field{Name: "kinds", Node: &Node{Kind: KindList, Doc: "Kinds shared with this peer.",
			Elem: &Node{Kind: KindEnum, Enum: fedKinds}}},
		Field{Name: "insecureLan", Node: &Node{Kind: KindBool, Default: "false",
			Doc: "Allow an http address when the peer is on a loopback or private network address."}},
		Field{Name: "fallback", Node: obj("When files are fetched from this peer instead of searching.",
			Field{Name: "stalled", Node: enum("automatic", "What happens when a local download stalls and the peer has the item: off ignores it, automatic fetches from the peer, manual offers it.", fedPolicies...)},
			Field{Name: "notFound", Node: enum("manual", "What happens when searches keep finding nothing and the peer has the item: off ignores it, automatic fetches from the peer, manual offers it.", fedPolicies...)},
			Field{Name: "held", Node: enum("automatic", "What happens to wanted items this peer already has: automatic fetches them from the peer (existing gaps first, then whatever is still missing an hour after it arrives), off leaves them to searches.", fedHeld...)},
			Field{Name: "afterMisses", Node: &Node{Kind: KindInt, Default: "3", Check: positiveInt,
				Doc: "Searches without a result before a not-found fallback applies."}},
			Field{Name: "downloadLimit", Node: &Node{Kind: KindInt, Default: "0", Check: nonNegative,
				Doc: "Most bytes per second for transfers from this peer; 0 means no limit."}},
			Field{Name: "window", Node: &Node{Kind: KindString, Check: checkWindow,
				Doc: "Local time span transfers may run in, as HH:MM-HH:MM (may wrap past midnight); leave empty for any time."}},
		)},
	)
}

func checkNodeID(s string) error {
	_, err := domain.ParseObjectKey(s)
	return err
}

func positiveDuration(s string) error {
	if d, _ := time.ParseDuration(s); d <= 0 {
		return fmt.Errorf("must be longer than 0")
	}
	return nil
}

func checkPushDelay(s string) error {
	if err := positiveDuration(s); err != nil {
		return err
	}
	if d, _ := time.ParseDuration(s); d > fedPushDelayMax {
		return fmt.Errorf("must be 5s or less")
	}
	return nil
}

func positiveInt(s string) error {
	if strings.HasPrefix(s, "-") || strings.Trim(s, "0+") == "" {
		return fmt.Errorf("must be 1 or more")
	}
	return nil
}

func checkWindow(s string) error {
	_, err := daywindow.Parse(s)
	return err
}

func federationOf(t tree, dataDir string) Federation {
	f, _ := t["federation"].(tree)
	node, _ := f["node"].(tree)
	tr, _ := f["transfers"].(tree)
	out := Federation{Mode: strOf(f["mode"]), Bootstrap: strOf(f["bootstrap"]),
		Node:      FederationNode{ID: strOf(node["id"]), Name: strOf(node["name"])},
		PushDelay: durOf(f["pushDelay"]), SyncInterval: durOf(f["syncInterval"]), HintWait: durOf(f["hintWait"]),
		AlertAfter: durOf(f["alertAfter"]), SearchesPerHour: intOf(f["searchesPerHour"]),
		Apply: map[domain.MediaKind][]string{}, Peers: map[string]FederationPeer{},
		Transfers: FederationTransfers{StagingDir: strOf(tr["stagingDir"]), MaxUploads: intOf(tr["maxUploads"]),
			UploadLimit: int64Of(tr["uploadLimit"]), MaxDownloads: intOf(tr["maxDownloads"])}}
	out.Enabled = boolOf(f["enabled"])
	if out.Transfers.StagingDir == "" {
		out.Transfers.StagingDir = filepath.Join(dataDir, "peer-downloads")
	}
	apply, _ := f["apply"].(tree)
	for kind, v := range apply {
		out.Apply[domain.MediaKind(kind)] = stringList(v.(tree)["tags"])
	}
	peers, _ := f["peers"].(tree)
	for id, v := range peers {
		out.Peers[id] = peerOf(id, v.(tree))
	}
	return out
}

func peerOf(id string, p tree) FederationPeer {
	fb, _ := p["fallback"].(tree)
	out := FederationPeer{ID: id, Name: strOf(p["name"]), URL: strOf(p["url"]), InsecureLan: boolOf(p["insecureLan"]),
		Fallback: PeerFallback{Stalled: strOf(fb["stalled"]), NotFound: strOf(fb["notFound"]), Held: strOf(fb["held"]), AfterMisses: intOf(fb["afterMisses"]),
			DownloadLimit: int64Of(fb["downloadLimit"]), Window: strOf(fb["window"])}}
	out.Token, _ = p["token"].(Secret)
	for _, k := range stringList(p["kinds"]) {
		out.Kinds = append(out.Kinds, domain.MediaKind(k))
	}
	return out
}

func durOf(v any) time.Duration { d, _ := v.(time.Duration); return d }

func int64Of(v any) int64 { n, _ := v.(int64); return n }

// fedChecker collects the federation rules that span several keys.
type fedChecker struct {
	c   *Config
	out Errors
}

func (k *fedChecker) add(path, format string, a ...any) {
	k.out = append(k.out, FieldError{Path: path, Loc: k.c.nearestLoc(path), Msg: fmt.Sprintf(format, a...)})
}

// federationErrors reports the federation settings that are missing or
// contradict each other or the rest of the configuration.
func (c *Config) federationErrors() Errors {
	k := &fedChecker{c: c}
	f := c.Federation
	if f.Enabled {
		k.required(f)
	}
	k.apply(f)
	k.staging(f.Transfers.StagingDir)
	k.sharedTokens(f)
	for _, id := range peerIDs(f) {
		k.peer(f, f.Peers[id])
	}
	return k.out
}

func peerIDs(f Federation) []string {
	ids := make([]string, 0, len(f.Peers))
	for id := range f.Peers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func (k *fedChecker) required(f Federation) {
	if f.Node.ID == "" {
		k.add("federation.node.id", "is required when federation is enabled")
	}
	if len(f.Peers) == 0 {
		k.add("federation.peers", "needs at least one peer when federation is enabled")
	}
	for _, id := range peerIDs(f) {
		p, base := f.Peers[id], "federation.peers."+id
		if p.URL == "" {
			k.add(base+".url", "is required")
		}
		if p.Token.Value() == "" {
			k.add(base+".token", "is required")
		}
		if len(p.Kinds) == 0 {
			k.add(base+".kinds", "needs at least one kind")
		}
	}
}

func (k *fedChecker) apply(f Federation) {
	for kind := range f.Apply {
		if kind != domain.KindTV && kind != domain.KindMusic {
			k.add("federation.apply."+string(kind), "%s has no tags to filter by; only tv and music can be narrowed", kind)
		}
	}
}

func (k *fedChecker) staging(dir string) {
	for _, r := range k.c.RootFolders {
		if within(r.Path, dir) {
			k.add("federation.transfers.stagingDir", "%s lies inside the root folder %s; use a folder outside every library", dir, r.Path)
		}
	}
}

// within reports whether path equals or lies below root.
func within(root, path string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (k *fedChecker) sharedTokens(f Federation) {
	seen := map[string]string{}
	for _, id := range peerIDs(f) {
		tok := f.Peers[id].Token.Value()
		if tok == "" {
			continue
		}
		if first, dup := seen[tok]; dup {
			k.add("federation.peers."+id+".token", "is the same token as peer %q; every peer needs its own", first)
			continue
		}
		seen[tok] = id
	}
}

func (k *fedChecker) peer(f Federation, p FederationPeer) {
	base := "federation.peers." + p.ID
	if p.ID == f.Node.ID {
		k.add(base, "a peer cannot have this instance's own node id %q", p.ID)
	}
	u, err := url.Parse(p.URL)
	if p.URL == "" || err != nil || u.Hostname() == "" {
		return // missing or malformed: reported by the leaf checks
	}
	if err := checkPeerScheme(u, p.InsecureLan); err != nil {
		k.add(base+".url", "%s: %v", p.URL, err)
	}
	if !httpx.HostAllowed(k.c.Server.EgressAllow, u.Hostname()) {
		k.add(base+".url", "host %s is not in server.egressAllow", u.Hostname())
	}
}

func checkPeerScheme(u *url.URL, insecureLan bool) error {
	switch {
	case u.Scheme == "https":
		return nil
	case !insecureLan:
		return fmt.Errorf("must be https, or http with insecureLan on a private network")
	case !privateHost(u.Hostname()):
		return fmt.Errorf("insecureLan allows http only for a loopback or private network host")
	}
	return nil
}

// privateHost reports whether every address of host is loopback or private.
func privateHost(host string) bool {
	ips := []net.IP{net.ParseIP(host)}
	if ips[0] == nil {
		var err error
		if ips, err = resolveHost(host); err != nil {
			return false
		}
	}
	return len(ips) > 0 && !slices.ContainsFunc(ips, func(ip net.IP) bool { return !ip.IsLoopback() && !ip.IsPrivate() })
}
