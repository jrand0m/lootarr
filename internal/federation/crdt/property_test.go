// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package crdt

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

// The convergence test runs random schedules of three nodes: local changes,
// pushes that are duplicated, reordered and lost, partitions, anti-entropy
// pulls that fall back to paged full-state transfer below a compaction
// floor, relays, compaction against acknowledged vectors, forgotten peers
// that come back with stale state, and a switch of every node to grow-only
// at its own time, and nodes that lose their database and come back with the
// same id on an empty store. After healing, every node must dump the same state, and
// that state must be the join of every change ever made: nothing lost,
// nothing removed brought back, and no dot issued twice.

var seedFlag = flag.Uint64("crdt.seed", 0, "run only the convergence schedule with this seed")

const scheduleSteps = 150

func scheduleSeeds() []uint64 {
	if *seedFlag != 0 {
		return []uint64{*seedFlag}
	}
	n := 1000
	if testing.Short() {
		n = 200
	}
	seeds := make([]uint64, n)
	for i := range seeds {
		seeds[i] = uint64(i) + 1
	}
	return seeds
}

func TestConvergence(t *testing.T) {
	seeds := scheduleSeeds()
	var tally simStats
	for _, seed := range seeds {
		if err := runSchedule(seed, &tally); err != nil {
			t.Fatalf("schedule seed %d (rerun: go test -run TestConvergence -args -crdt.seed=%d): %v", seed, seed, err)
		}
	}
	if *seedFlag == 0 && (tally.snapshots == 0 || tally.chained == 0 || tally.rejoins == 0 || tally.switches == 0 || tally.restarts == 0) {
		t.Fatalf("schedules missed a scenario: %+v", tally)
	}
	t.Logf("%d schedules: %+v", len(seeds), tally)
}

type simStats struct {
	snapshots int // full-state recoveries
	chained   int // recoveries from a node that itself recovered by full state
	rejoins   int // forgotten peers that came back
	switches  int // nodes switched to grow-only
	restarts  int // nodes that came back on an empty store
}

type simNode struct {
	id        string
	origin    string // the id and the incarnation of its current store
	mode      Mode
	time      *fakeTime
	clock     *Clock
	w         *Writer
	items     map[ItemKey]Item
	seen      VersionVector
	floor     VersionVector
	log       map[Dot]Delta
	acks      map[string]VersionVector
	forgotten map[string]bool
	observed  map[ItemKey][]Dot // add tags last applied to the library
	recovered bool
	switchAt  int
}

type message struct {
	from, to *simNode
	d        Delta
}

type sim struct {
	r        *rand.Rand
	restarts int
	nodes    []*simNode
	down     map[[2]string]bool
	inbox    []message
	all      []Delta
	stats    *simStats
}

var simKeys = []ItemKey{
	{kind: domain.KindMovie, scheme: "tmdb", id: "1"},
	{kind: domain.KindMovie, scheme: "tmdb", id: "2"},
	{kind: domain.KindMusic, scheme: "mb", id: artistMBID},
}

func runSchedule(seed uint64, stats *simStats) error {
	s := newSim(seed, stats)
	for step := range scheduleSteps {
		s.switchModes(step)
		s.step()
	}
	return s.heal()
}

func newSim(seed uint64, stats *simStats) *sim {
	s := &sim{r: rand.New(rand.NewPCG(seed, seed^0x5eed)), down: map[[2]string]bool{}, stats: stats}
	switching := s.r.IntN(2) == 0
	// sa's store predates incarnations: its streams name the bare node id.
	for i, id := range []string{"sa", "ee", "ef"} {
		n := &simNode{id: id, origin: OriginOf(id, []string{"", "k1", "k1"}[i]), mode: ObservedRemove,
			time: &fakeTime{ms: 1_000_000 + int64(s.r.IntN(50))}, switchAt: -1}
		if switching {
			n.switchAt = s.r.IntN(scheduleSteps)
		}
		s.nodes = append(s.nodes, n)
	}
	for _, n := range s.nodes {
		s.emptyStore(n)
	}
	return s
}

// emptyStore gives n an empty store under its current origin: no
// documents, no log, nothing seen or acknowledged.
func (s *sim) emptyStore(n *simNode) {
	n.clock = NewClock(n.id, HLC{}, n.time.now)
	n.items, n.seen, n.floor, n.log = map[ItemKey]Item{}, VersionVector{}, VersionVector{}, map[Dot]Delta{}
	n.acks, n.forgotten, n.observed, n.recovered = map[string]VersionVector{}, map[string]bool{}, map[ItemKey][]Dot{}, false
	for _, p := range s.peers(n) {
		n.acks[p.id] = VersionVector{}
	}
	n.w = NewWriter(n.origin, n.mode, n.clock, n.seen)
}

// restartEmpty loses n's database once a peer has pulled everything it
// held (what never left a lost store is lost for good): n comes back with
// the same id on an empty store, as a new incarnation. Its peers keep what
// they knew of it.
func (s *sim) restartEmpty(n *simNode) {
	o := s.other(n)
	if !s.linked(n, o) {
		return
	}
	s.sync(n, o)
	s.restarts++
	s.stats.restarts++
	n.origin = OriginOf(n.id, fmt.Sprintf("r%d", s.restarts))
	s.emptyStore(n)
}

func (s *sim) peers(n *simNode) []*simNode {
	return slices.DeleteFunc(slices.Clone(s.nodes), func(p *simNode) bool { return p == n })
}

func (s *sim) pick() *simNode { return s.nodes[s.r.IntN(len(s.nodes))] }

func (s *sim) other(n *simNode) *simNode { ps := s.peers(n); return ps[s.r.IntN(len(ps))] }

func (s *sim) step() {
	n := s.pick()
	n.time.ms += int64(s.r.IntN(4))
	switch c := s.r.IntN(100); {
	case c < 28:
		s.localOp(n, simKeys[s.r.IntN(len(simKeys))])
	case c < 40:
		s.push(n, s.other(n))
	case c < 58:
		s.deliver()
	case c < 62:
		s.lose()
	case c < 72:
		s.sync(s.other(n), n)
	case c < 82:
		s.compact(n)
	case c < 88:
		s.togglePartition(n, s.other(n))
	case c < 91:
		s.forget(n, s.other(n))
	case c < 94:
		s.staleRejoin(n)
	case c < 96:
		n.refreshObserved(simKeys[s.r.IntN(len(simKeys))])
	case c < 97:
		s.restartEmpty(n)
	default:
		n.time.ms -= int64(s.r.IntN(20)) // the wall clock steps back
	}
}

func (s *sim) switchModes(step int) {
	for _, n := range s.nodes {
		if n.switchAt == step {
			n.mode, n.switchAt = GrowOnly, -1
			n.w = NewWriter(n.origin, GrowOnly, n.clock, n.seen)
			s.stats.switches++
		}
	}
}

func (s *sim) localOp(n *simNode, key ItemKey) {
	switch s.r.IntN(5) {
	case 0, 1:
		s.issue(n, n.w.Add(key))
	case 2:
		if d, ok := n.w.Remove(key, n.observed[key]); ok {
			s.issue(n, d)
		}
	case 3:
		d, _ := n.w.Set(key, []string{"monitored", "profile"}[s.r.IntN(2)], json.RawMessage(fmt.Sprint(s.r.IntN(3))))
		s.issue(n, d)
	default:
		h := Hint{Title: fmt.Sprintf("Release %d", s.r.IntN(5)), Protocol: domain.ProtoUsenet, Size: int64(s.r.IntN(9)),
			Quality: []string{"flac", "mp3-320"}[s.r.IntN(2)], IndexerDef: "newznab@indexer.example.com"}
		d, _ := n.w.PutHint(key, "", h, nil)
		s.issue(n, d)
	}
}

func (s *sim) issue(n *simNode, d Delta) {
	s.all = append(s.all, d)
	n.merge(d)
}

func (s *sim) linked(a, b *simNode) bool {
	return !s.down[pairOf(a, b)] && a.mode == b.mode
}

func pairOf(a, b *simNode) [2]string {
	if a.id < b.id {
		return [2]string{a.id, b.id}
	}
	return [2]string{b.id, a.id}
}

func (s *sim) togglePartition(a, b *simNode) { s.down[pairOf(a, b)] = !s.down[pairOf(a, b)] }

// push sends a few logged changes, own or relayed, towards a peer.
func (s *sim) push(from, to *simNode) {
	dots := slices.SortedFunc(maps.Keys(from.log), Dot.Compare)
	for range min(len(dots), 1+s.r.IntN(4)) {
		s.inbox = append(s.inbox, message{from: from, to: to, d: from.log[dots[s.r.IntN(len(dots))]]})
	}
}

// deliver hands one message over in random order; some stay to arrive again.
func (s *sim) deliver() {
	if len(s.inbox) == 0 {
		return
	}
	i := s.r.IntN(len(s.inbox))
	m := s.inbox[i]
	if s.r.IntN(5) != 0 {
		s.inbox = slices.Delete(s.inbox, i, i+1)
	}
	if s.linked(m.from, m.to) {
		m.to.receive(m.d)
		s.ack(m.from, m.to)
	}
}

func (s *sim) lose() {
	if len(s.inbox) > 0 {
		i := s.r.IntN(len(s.inbox))
		s.inbox = slices.Delete(s.inbox, i, i+1)
	}
}

// sync is one anti-entropy pull of b from a: full state for each kind where b
// is below a's floor, then every logged change b has not seen.
func (s *sim) sync(a, b *simNode) {
	if a == b || !s.linked(a, b) {
		return
	}
	s.hello(a, b)
	s.hello(b, a)
	for _, k := range belowFloor(b, a) {
		s.snapshot(b, a, k)
	}
	var missing []Delta
	for _, d := range slices.SortedFunc(maps.Keys(a.log), Dot.Compare) {
		if !b.seen.Covers(d) {
			missing = append(missing, a.log[d])
		}
	}
	s.r.Shuffle(len(missing), func(i, j int) { missing[i], missing[j] = missing[j], missing[i] })
	for _, d := range missing {
		b.receive(d)
	}
	s.ack(a, b)
	s.ack(b, a)
}

// hello brings a forgotten peer back as a new peer with nothing acknowledged.
func (s *sim) hello(n, peer *simNode) {
	if n.forgotten[peer.id] {
		n.forgotten[peer.id] = false
		n.acks[peer.id] = VersionVector{}
		s.stats.rejoins++
	}
}

func (s *sim) ack(n, peer *simNode) {
	if !n.forgotten[peer.id] {
		n.acks[peer.id] = peer.seen.Clone()
	}
}

func belowFloor(b, a *simNode) []domain.MediaKind {
	var kinds []domain.MediaKind
	for _, st := range slices.SortedFunc(maps.Keys(a.floor), compareStreams) {
		if b.seen[st] < a.floor[st] && !slices.Contains(kinds, st.Kind) {
			kinds = append(kinds, st.Kind)
		}
	}
	return kinds
}

func compareStreams(x, y Stream) int { return strings.Compare(x.String(), y.String()) }

// snapshot pages a's documents of kind into b. a keeps changing between
// pages; b adopts the vector a sent with the first page and raises its floor
// to it, because its log holds nothing below it.
func (s *sim) snapshot(b, a *simNode, kind domain.MediaKind) {
	first := a.seen.Only(kind)
	s.stats.snapshots++
	if a.recovered {
		s.stats.chained++
	}
	for _, k := range slices.SortedFunc(maps.Keys(a.items), func(x, y ItemKey) int { return strings.Compare(x.String(), y.String()) }) {
		if k.Kind() != kind {
			continue
		}
		in := roundTrip(a.items[k])
		b.items[k] = JoinState(b.item(k), b.ctx(), in, first)
		if s.r.IntN(3) == 0 {
			s.localOp(a, k)
		}
	}
	b.seen = b.seen.Join(first)
	b.floor = b.floor.Join(first)
	for st := range first {
		b.advance(st)
	}
	b.recovered = true
}

func (s *sim) compact(n *simNode) {
	acked := []VersionVector{}
	for _, id := range slices.Sorted(maps.Keys(n.acks)) {
		acked = append(acked, n.acks[id])
	}
	for k, it := range n.items {
		n.items[k] = Compact(it, n.seen, acked)
	}
	n.floor = n.floor.Join(Meet(append([]VersionVector{n.seen}, acked...)...))
	for d := range n.log {
		if n.floor.Covers(d) {
			delete(n.log, d)
		}
	}
}

// staleRejoin cuts p off; the others forget it, remove items, sync and
// compact without it, and then p comes back holding adds they compacted.
func (s *sim) staleRejoin(p *simNode) {
	others := s.peers(p)
	for _, o := range others {
		s.down[pairOf(p, o)] = true
		s.forget(o, p)
	}
	for range 12 {
		o, k := others[s.r.IntN(2)], simKeys[s.r.IntN(len(simKeys))]
		switch s.r.IntN(4) {
		case 0:
			o.refreshObserved(k)
			if d, ok := o.w.Remove(k, o.observed[k]); ok {
				s.issue(o, d)
			}
		case 1:
			s.localOp(o, k)
		case 2:
			s.sync(others[0], others[1])
			s.sync(others[1], others[0])
		default:
			s.compact(o)
		}
	}
	for _, o := range others {
		s.down[pairOf(p, o)] = false
	}
}

func (s *sim) forget(n, peer *simNode) {
	if !n.forgotten[peer.id] {
		n.forgotten[peer.id] = true
		delete(n.acks, peer.id)
	}
}

func (n *simNode) ctx() VersionVector { return n.seen.Join(n.floor) }

func (n *simNode) item(k ItemKey) Item {
	if it, ok := n.items[k]; ok {
		return it
	}
	return NewItem(k)
}

func (n *simNode) receive(d Delta) {
	d = roundTrip(d)
	if _, dup := n.log[d.Dot]; dup || n.seen.Covers(d.Dot) {
		return
	}
	n.clock.Observe(d.Stamp)
	n.merge(d)
}

// merge joins a change into its document, logs it and advances the vector,
// as the storage layer does in one transaction.
func (n *simNode) merge(d Delta) {
	n.items[d.Item.Key] = Join(n.item(d.Item.Key), n.ctx(), d.Item)
	n.log[d.Dot] = d
	n.advance(d.Dot.Stream)
}

func (n *simNode) advance(st Stream) {
	n.seen.Advance(st, func(c uint64) bool { _, ok := n.log[Dot{Stream: st, Counter: c}]; return ok })
}

// refreshObserved models the library catching up with the document.
func (n *simNode) refreshObserved(k ItemKey) {
	it := n.item(k)
	var live []Dot
	for _, d := range slices.SortedFunc(maps.Keys(it.Adds), Dot.Compare) {
		if _, gone := it.Removed[d]; !gone {
			live = append(live, d)
		}
	}
	n.observed[k] = live
}

func (n *simNode) dump() string { return string(Dump(slices.Collect(maps.Values(n.items)))) }

func roundTrip[T any](v T) T {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var out T
	if err := json.Unmarshal(b, &out); err != nil {
		panic(fmt.Sprintf("%v: %s", err, b))
	}
	return out
}

// heal ends the schedule: every node takes its mode switch, partitions end,
// in-flight messages are dropped, the nodes are linked in a chain, and rounds
// of pairwise anti-entropy run until nothing changes. Then every dump must
// equal the join of all changes, also after a final compaction, and every
// node must have seen every change.
func (s *sim) heal() error {
	if slices.ContainsFunc(s.nodes, func(n *simNode) bool { return n.mode == GrowOnly || n.switchAt >= 0 }) {
		s.forceSwitch()
	}
	s.inbox = nil
	s.line()
	if err := s.syncUntilStable(); err != nil {
		return err
	}
	if err := s.checkDotsUnique(); err != nil {
		return err
	}
	want := string(Dump(mergeAll(s.all, nil)))
	if err := s.checkDumps(want, "after healing"); err != nil {
		return err
	}
	if err := s.checkVectors(); err != nil {
		return err
	}
	for _, n := range s.nodes {
		s.compact(n)
	}
	return s.checkDumps(want, "after compaction")
}

// line heals the partitions into a random chain x - y - z: the ends reach
// each other only through the middle node, which relays changes and serves
// full state it may itself have recovered by full state.
func (s *sim) line() {
	order := slices.Clone(s.nodes)
	s.r.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	s.down = map[[2]string]bool{pairOf(order[0], order[2]): true}
}

func (s *sim) forceSwitch() {
	for _, n := range s.nodes {
		if n.mode != GrowOnly {
			n.switchAt = scheduleSteps
		}
	}
	s.switchModes(scheduleSteps)
}

func (s *sim) syncUntilStable() error {
	for range 10 {
		before := s.fingerprint()
		for _, a := range s.nodes {
			for _, b := range s.peers(a) {
				s.sync(a, b)
			}
		}
		if s.fingerprint() == before {
			return nil
		}
	}
	return errors.New("anti-entropy did not settle in 10 rounds")
}

func (s *sim) fingerprint() string {
	var out string
	for _, n := range s.nodes {
		v, _ := json.Marshal(n.seen)
		out += n.dump() + string(v) + "\n"
	}
	return out
}

// checkVectors: after healing every node has seen every change, including
// those it only learned of through a full-state transfer.
func (s *sim) checkVectors() error {
	want := allSeen(s.all)
	for _, n := range s.nodes {
		if !maps.Equal(n.seen, want) {
			return fmt.Errorf("node %s has seen %v, want %v", n.id, n.seen, want)
		}
	}
	return nil
}

// checkDotsUnique: no two changes ever made share a dot, so none of them
// is taken for a duplicate of another and dropped.
func (s *sim) checkDotsUnique() error {
	issued := map[Dot]bool{}
	for _, d := range s.all {
		if issued[d.Dot] {
			return fmt.Errorf("dot %s/%d issued twice", d.Dot.Stream, d.Dot.Counter)
		}
		issued[d.Dot] = true
	}
	return nil
}

func (s *sim) checkDumps(want, when string) error {
	for _, n := range s.nodes {
		if got := n.dump(); got != want {
			return fmt.Errorf("%s node %s dumps\n%s\nwant (join of every change)\n%s", when, n.id, got, want)
		}
	}
	return nil
}
