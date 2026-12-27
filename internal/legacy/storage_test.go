// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package legacy

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestStorageThatIsAwayAnswersTryLater(t *testing.T) {
	w := httptest.NewRecorder()
	(&Service{}).writeErr(w, domain.StorageAwayError{Folders: []domain.AwayFolder{{Path: "/tv", Reason: "is missing"}}})
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "/tv is missing") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
