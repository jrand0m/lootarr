// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package scrape

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

// hexHash builds a distinct 40-character hex info hash from n.
func hexHash(n int) string { return fmt.Sprintf("%040x", n+1) }

func rawHash(t *testing.T, h string) hash {
	t.Helper()
	b, err := hex.DecodeString(h)
	if err != nil || len(b) != 20 {
		t.Fatalf("bad test hash %q", h)
	}
	return hash(b)
}

// counts answers count(n) for the n-th test hash.
func counts(t *testing.T, n int, count func(int) Count) map[hash]Count {
	t.Helper()
	out := map[hash]Count{}
	for i := range n {
		out[rawHash(t, hexHash(i))] = count(i)
	}
	return out
}

func hashes(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = hexHash(i)
	}
	return out
}

// udpTracker is a BEP 15 tracker on loopback. Mode selects a misbehaviour:
// "silent" never answers, "dropFirst" ignores the first connect, "connShort",
// "error", "short", "tiny", "tx" and "action" spoil the reply.
type udpTracker struct {
	conn   net.PacketConn
	counts map[hash]Count
	mode   string

	mu       sync.Mutex
	connects int
	scrapes  []int // hashes per scrape request
}

const fakeConnID uint64 = 0x1122334455667788

func newUDPTracker(t *testing.T, counts map[hash]Count, mode string) *udpTracker {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &udpTracker{conn: conn, counts: counts, mode: mode}
	t.Cleanup(func() { _ = conn.Close() })
	go f.serve()
	return f
}

func (f *udpTracker) url() string { return "udp://" + f.conn.LocalAddr().String() + "/announce" }

func (f *udpTracker) serve() {
	buf := make([]byte, 4096)
	for {
		n, addr, err := f.conn.ReadFrom(buf)
		if err != nil {
			return
		}
		if reply := f.answer(slices.Clone(buf[:n])); reply != nil {
			_, _ = f.conn.WriteTo(reply, addr)
		}
	}
}

func (f *udpTracker) answer(req []byte) []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(req) < 16 {
		return nil
	}
	tx := binary.BigEndian.Uint32(req[12:16])
	switch binary.BigEndian.Uint32(req[8:12]) {
	case actionConnect:
		return f.connect(req, tx)
	case actionScrape:
		return f.scrape(req, tx)
	}
	return nil
}

func (f *udpTracker) connect(req []byte, tx uint32) []byte {
	f.connects++
	if binary.BigEndian.Uint64(req[:8]) != udpProtocolID || len(req) != 16 || f.mode == "silent" ||
		(f.mode == "dropFirst" && f.connects == 1) {
		return nil
	}
	reply := header(actionConnect, tx)
	if f.mode == "connShort" {
		return reply
	}
	return binary.BigEndian.AppendUint64(reply, fakeConnID)
}

func (f *udpTracker) scrape(req []byte, tx uint32) []byte {
	if binary.BigEndian.Uint64(req[:8]) != fakeConnID {
		return append(header(actionError, tx), "bad connection"...)
	}
	f.scrapes = append(f.scrapes, (len(req)-16)/20)
	reply := header(actionScrape, tx)
	for i := 16; i+20 <= len(req); i += 20 {
		c := f.counts[hash(req[i:i+20])]
		reply = binary.BigEndian.AppendUint32(reply, uint32(c.Seeders))
		reply = binary.BigEndian.AppendUint32(reply, 99)
		reply = binary.BigEndian.AppendUint32(reply, uint32(c.Leechers))
	}
	return f.spoil(reply, tx)
}

func (f *udpTracker) spoil(reply []byte, tx uint32) []byte {
	switch f.mode {
	case "error":
		return append(header(actionError, tx), "busy"...)
	case "short":
		return reply[:len(reply)-1]
	case "tiny":
		return reply[:7]
	case "tx":
		return append(header(actionScrape, tx+1), reply[8:]...)
	case "action":
		return append(header(actionConnect, tx), reply[8:]...)
	}
	return reply
}

func header(action, tx uint32) []byte {
	return binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(nil, action), tx)
}

func (f *udpTracker) stats() (int, []int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.connects, slices.Sorted(slices.Values(f.scrapes))
}

// httpTracker is a BEP 48 tracker on loopback. Reply, when set, overrides
// the answer for one request; extra adds a hash nobody asked about.
type httpTracker struct {
	srv    *httptest.Server
	counts map[hash]Count
	reply  func(n int, w http.ResponseWriter) bool
	extra  bool

	mu       sync.Mutex
	requests []*http.Request
	batches  []int
}

func newHTTPTracker(t *testing.T, counts map[hash]Count) *httpTracker {
	t.Helper()
	f := &httpTracker{counts: counts}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *httpTracker) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.requests = append(f.requests, r)
	asked := r.URL.Query()["info_hash"]
	f.batches = append(f.batches, len(asked))
	n := len(f.requests)
	f.mu.Unlock()
	if f.reply != nil && f.reply(n, w) {
		return
	}
	_, _ = w.Write([]byte(f.body(asked)))
}

func (f *httpTracker) body(asked []string) string {
	var b strings.Builder
	b.WriteString("d5:filesd")
	if f.extra {
		b.WriteString("20:" + strings.Repeat("z", 20) + "d8:completei5ee")
	}
	for _, h := range asked {
		if c, ok := f.counts[hash([]byte(h))]; ok {
			fmt.Fprintf(&b, "20:%sd8:completei%de10:downloadedi99e10:incompletei%dee", h, c.Seeders, c.Leechers)
		}
	}
	b.WriteString("ee")
	return b.String()
}

func (f *httpTracker) stats() ([]*http.Request, []int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.requests), slices.Sorted(slices.Values(f.batches))
}
