// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package plugin

import "testing"

type bookFake struct{ BookMetadata }

func TestBookMetadataPoint(t *testing.T) {
	var impl any = bookFake{}
	if _, ok := As[BookMetadata](impl); !ok {
		t.Fatal("a book metadata implementation is found through As")
	}
	if _, ok := As[BookMetadata](struct{ Tester }{}); ok {
		t.Fatal("a bare tester is no book metadata")
	}
}
