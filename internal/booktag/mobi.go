// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package booktag

import (
	"encoding/binary"
	"io"
	"os"
)

// maxMOBI bounds the bytes read from a MOBI/AZW3 file: the headers sit at
// its start.
const maxMOBI = 64 << 10

// EXTH record types read.
const (
	exthAuthor = 100
	exthISBN   = 104
	exthASIN   = 113
	exthTitle  = 503
)

// readMOBI reads the EXTH records after the MOBI header of record 0.
func readMOBI(f *os.File, size int64) Evidence {
	buf := make([]byte, min(size, maxMOBI))
	if _, err := io.ReadFull(f, buf); err != nil || len(buf) < 86 || string(buf[60:68]) != "BOOKMOBI" {
		return Evidence{}
	}
	rec0 := int(binary.BigEndian.Uint32(buf[78:]))
	mobi := rec0 + 16
	if !fits(buf, mobi, 0x70+4) || string(buf[mobi:mobi+4]) != "MOBI" || binary.BigEndian.Uint32(buf[mobi+0x70:])&0x40 == 0 {
		return Evidence{}
	}
	exth := mobi + int(binary.BigEndian.Uint32(buf[mobi+4:]))
	if !fits(buf, exth, 12) || string(buf[exth:exth+4]) != "EXTH" {
		return Evidence{}
	}
	return exthEvidence(buf, exth+12, int(binary.BigEndian.Uint32(buf[exth+8:])))
}

// exthEvidence walks n EXTH records from off.
func exthEvidence(buf []byte, off, n int) Evidence {
	ev := Evidence{Source: SourceMOBI}
	var ids []string
	for range n {
		if !fits(buf, off, 8) {
			break
		}
		typ, l := binary.BigEndian.Uint32(buf[off:]), int(binary.BigEndian.Uint32(buf[off+4:]))
		if l < 8 || !fits(buf, off, l) {
			break
		}
		v := string(buf[off+8 : off+l])
		switch typ {
		case exthAuthor:
			ev.Author = v
		case exthTitle:
			ev.Title = v
		case exthISBN:
			ids = append(ids, v)
		case exthASIN:
			ev.ASIN = v
		}
		off += l
	}
	ev.ISBNs = isbns(ids...)
	return ev
}

// fits reports whether n bytes from off lie inside buf.
func fits(buf []byte, off, n int) bool { return off >= 0 && n >= 0 && off+n <= len(buf) }
