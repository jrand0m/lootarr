// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package scrape

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"os"
	"slices"
	"time"
)

const (
	udpProtocolID uint64 = 0x41727101980
	actionConnect uint32 = 0
	actionScrape  uint32 = 2
	actionError   uint32 = 3
)

var errReply = errors.New("tracker sent an unexpected reply")

// overUDP scrapes a UDP tracker, trying once more when an attempt times out.
func (s *Scraper) overUDP(addr string) scrapeFunc {
	return func(ctx context.Context, hashes []hash) (map[hash]Count, error) {
		found, err := s.udpAttempt(ctx, addr, hashes)
		if errors.Is(err, os.ErrDeadlineExceeded) {
			found, err = s.udpAttempt(ctx, addr, hashes)
		}
		return found, err
	}
}

// udpAttempt connects and scrapes within half the timeout, so that a retry
// still finishes within it.
func (s *Scraper) udpAttempt(ctx context.Context, addr string, hashes []hash) (map[hash]Count, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout()/2)
	defer cancel()
	conn, err := s.dial()(ctx, "udp", addr)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()
	reply, err := udpConnect(conn)
	if err != nil {
		return nil, err
	}
	return udpScrape(conn, reply[8:16], hashes)
}

// udpConnect asks for the connection id the tracker expects on a scrape; it
// follows the action and transaction in the reply.
func udpConnect(conn net.Conn) ([]byte, error) {
	tx := rand.Uint32()
	req := binary.BigEndian.AppendUint64(nil, udpProtocolID)
	req = binary.BigEndian.AppendUint32(req, actionConnect)
	req = binary.BigEndian.AppendUint32(req, tx)
	return exchange(conn, req, tx, actionConnect, 16)
}

// udpScrape reads seeders, completed and leechers for every hash, in order.
func udpScrape(conn net.Conn, id []byte, hashes []hash) (map[hash]Count, error) {
	tx := rand.Uint32()
	req := slices.Clone(id)
	req = binary.BigEndian.AppendUint32(req, actionScrape)
	req = binary.BigEndian.AppendUint32(req, tx)
	for _, h := range hashes {
		req = append(req, h[:]...)
	}
	reply, err := exchange(conn, req, tx, actionScrape, 8+12*len(hashes))
	if err != nil {
		return nil, err
	}
	out := make(map[hash]Count, len(hashes))
	for i, h := range hashes {
		entry := reply[8+12*i:]
		out[h] = Count{Seeders: int32At(entry[0:4]), Leechers: int32At(entry[8:12])}
	}
	return out, nil
}

func int32At(b []byte) int { return int(int32(binary.BigEndian.Uint32(b))) }

// exchange sends one request and returns a reply of the given action and
// transaction that is at least size bytes long.
func exchange(conn net.Conn, req []byte, tx, action uint32, size int) ([]byte, error) {
	if _, err := conn.Write(req); err != nil {
		return nil, err
	}
	buf := make([]byte, 2048)
	n, err := conn.Read(buf)
	if err != nil {
		return nil, err
	}
	return checkReply(buf[:n:n], tx, action, size)
}

// checkReply rejects replies to other transactions, other actions, tracker
// errors and replies too short to hold what was asked.
func checkReply(reply []byte, tx, action uint32, size int) ([]byte, error) {
	if len(reply) < 8 || binary.BigEndian.Uint32(reply[4:8]) != tx {
		return nil, errReply
	}
	switch binary.BigEndian.Uint32(reply[:4]) {
	case actionError:
		return nil, fmt.Errorf("tracker error: %s", reply[8:])
	case action:
		if len(reply) >= size {
			return reply, nil
		}
	}
	return nil, errReply
}
