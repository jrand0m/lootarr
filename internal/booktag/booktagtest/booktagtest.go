// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Package booktagtest writes minimal book files for tests: an EPUB with
// its package document, a MOBI with an EXTH header, and MP3 files with ID3
// tags. The content is invented.
package booktagtest

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// Book is what a generated file says about itself.
type Book struct {
	Title, Author string
	ISBN, ASIN    string
	// ISBNScheme writes the ISBN as an identifier with an ISBN scheme
	// attribute instead of the urn:isbn: form.
	ISBNScheme bool
	// Audio tags.
	Album       string
	Track, Disc int
}

// write stores body at path, creating its folder.
func write(t testing.TB, path string, body []byte) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// EPUB writes an EPUB whose package document names b.
func EPUB(t testing.TB, path string, b Book) string {
	t.Helper()
	return write(t, path, EPUBBytes(t, b, ""))
}

// EPUBBytes is an EPUB's bytes; pad grows the package document (to test
// the size limit).
func EPUBBytes(t testing.TB, b Book, pad string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	put := func(name, body string) {
		w, err := z.Create(name)
		if err == nil {
			_, err = w.Write([]byte(body))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	put("mimetype", "application/epub+zip")
	put("META-INF/container.xml", `<?xml version="1.0"?><container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">`+
		`<rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`)
	ids := ""
	if b.ISBN != "" && b.ISBNScheme {
		ids += `<dc:identifier opf:scheme="ISBN">` + b.ISBN + `</dc:identifier>`
	} else if b.ISBN != "" {
		ids += `<dc:identifier id="pub-id">urn:isbn:` + b.ISBN + `</dc:identifier>`
	}
	if b.ASIN != "" {
		ids += `<dc:identifier opf:scheme="AMAZON">` + b.ASIN + `</dc:identifier>`
	}
	put("OEBPS/content.opf", `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0">`+
		`<metadata xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:opf="http://www.idpf.org/2007/opf">`+
		`<dc:title>`+b.Title+`</dc:title><dc:creator>`+b.Author+`</dc:creator>`+ids+`<dc:language>en</dc:language>`+
		`</metadata><!--`+pad+`--></package>`)
	put("OEBPS/text.xhtml", "<html><body><p>Invented text.</p></body></html>")
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// MOBI writes a MOBI (or AZW3) with an EXTH header naming b.
func MOBI(t testing.TB, path string, b Book) string {
	t.Helper()
	return write(t, path, MOBIBytes(b))
}

// MOBIBytes is a MOBI's bytes: a PalmDB header with one record holding the
// PalmDOC and MOBI headers and the EXTH records.
func MOBIBytes(b Book) []byte {
	var exth [][]byte
	add := func(typ uint32, v string) {
		if v != "" {
			rec := binary.BigEndian.AppendUint32(nil, typ)
			rec = binary.BigEndian.AppendUint32(rec, uint32(8+len(v)))
			exth = append(exth, append(rec, v...))
		}
	}
	add(100, b.Author)
	add(503, b.Title)
	add(104, b.ISBN)
	add(113, b.ASIN)
	recs := bytes.Join(exth, nil)
	ex := append([]byte("EXTH"), binary.BigEndian.AppendUint32(nil, uint32(12+len(recs)))...)
	ex = binary.BigEndian.AppendUint32(ex, uint32(len(exth)))
	ex = append(ex, recs...)
	const mobiLen = 232
	mobi := make([]byte, mobiLen)
	copy(mobi, "MOBI")
	binary.BigEndian.PutUint32(mobi[4:], mobiLen)
	binary.BigEndian.PutUint32(mobi[0x80-16:], 0x40) // EXTH present
	rec0 := append(make([]byte, 16), mobi...)
	rec0 = append(rec0, ex...)
	head := make([]byte, 78)
	copy(head, "Invented Book")
	copy(head[60:], "BOOKMOBI")
	binary.BigEndian.PutUint16(head[76:], 1)
	list := binary.BigEndian.AppendUint32(nil, uint32(78+8+2))
	list = append(list, 0, 0, 0, 0)
	out := append(head, list...)
	out = append(out, 0, 0)
	return append(out, rec0...)
}

// MP3 writes an MP3 with ID3v2.3 title, artist, album, track and disc tags
// and a few silent frames.
func MP3(t testing.TB, path string, b Book) string {
	t.Helper()
	frame := func(id, v string) []byte {
		if v == "" || v == "0" {
			return nil
		}
		body := append([]byte{3}, v...)
		f := append([]byte(id), binary.BigEndian.AppendUint32(nil, uint32(len(body)))...)
		return append(append(f, 0, 0), body...)
	}
	tags := bytes.Join([][]byte{frame("TIT2", b.Title), frame("TPE1", b.Author), frame("TALB", b.Album),
		frame("TRCK", strconv.Itoa(b.Track)), frame("TPOS", strconv.Itoa(b.Disc))}, nil)
	tags = append(tags, make([]byte, 16)...)
	n := len(tags)
	head := append([]byte("ID3"), 3, 0, 0, byte(n>>21&0x7f), byte(n>>14&0x7f), byte(n>>7&0x7f), byte(n&0x7f))
	body := append(head, tags...)
	for range 3 {
		f := make([]byte, 417)
		copy(f, []byte{0xff, 0xfb, 0x90, 0x64})
		body = append(body, f...)
	}
	return write(t, path, body)
}

// Chapters writes n numbered MP3 chapters of b into dir ("01.mp3" …),
// tagged with their track numbers when tagged is true.
func Chapters(t testing.TB, dir string, b Book, n int, tagged bool) []string {
	t.Helper()
	out := make([]string, 0, n)
	for i := 1; i <= n; i++ {
		c := b
		c.Title = fmt.Sprintf("%s %02d", b.Title, i)
		if tagged {
			c.Track = i
		} else {
			c.Album, c.Track, c.Title = "", 0, ""
		}
		out = append(out, MP3(t, filepath.Join(dir, fmt.Sprintf("%02d.mp3", i)), c))
	}
	return out
}

// Plain writes a file with filler content (a PDF, an untagged M4B).
func Plain(t testing.TB, path string) string {
	t.Helper()
	return write(t, path, []byte("invented content"))
}
