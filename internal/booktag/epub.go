// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package booktag

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"os"
	"path"
	"strings"
)

// maxOPF bounds the package document read from an EPUB.
const maxOPF = 1 << 20

type container struct {
	Rootfiles []struct {
		FullPath string `xml:"full-path,attr"`
	} `xml:"rootfiles>rootfile"`
}

type opf struct {
	Titles      []string `xml:"metadata>title"`
	Creators    []string `xml:"metadata>creator"`
	Identifiers []struct {
		Scheme string `xml:"scheme,attr"`
		Value  string `xml:",chardata"`
	} `xml:"metadata>identifier"`
}

// readEPUB reads the package document the container names.
func readEPUB(f *os.File, size int64) Evidence {
	z, err := zip.NewReader(f, size)
	if err != nil {
		return Evidence{}
	}
	var c container
	if !decodeEntry(z, "META-INF/container.xml", &c) || len(c.Rootfiles) == 0 {
		return Evidence{}
	}
	var p opf
	if !decodeEntry(z, path.Clean(c.Rootfiles[0].FullPath), &p) {
		return Evidence{}
	}
	ev := Evidence{Source: SourceEPUB, Title: first(p.Titles), Author: first(p.Creators)}
	ev.ASIN, ev.ISBNs = identifiers(p)
	return ev
}

// identifiers splits the package's identifiers into its ASIN and its valid
// ISBNs.
func identifiers(p opf) (string, []string) {
	asin := ""
	var ids []string
	for _, id := range p.Identifiers {
		switch strings.ToUpper(id.Scheme) {
		case "AMAZON", "ASIN", "MOBI-ASIN":
			asin = strings.TrimSpace(id.Value)
		default:
			ids = append(ids, id.Value)
		}
	}
	return asin, isbns(ids...)
}

// decodeEntry decodes one zip entry of at most maxOPF bytes.
func decodeEntry(z *zip.Reader, name string, into any) bool {
	for _, e := range z.File {
		if e.Name != name || e.UncompressedSize64 > maxOPF {
			continue
		}
		r, err := e.Open()
		if err != nil {
			return false
		}
		defer r.Close()
		return xml.NewDecoder(io.LimitReader(r, maxOPF)).Decode(into) == nil
	}
	return false
}

func first(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return strings.TrimSpace(s[0])
}
