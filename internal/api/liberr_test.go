// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestALibraryErrorAnswersWithItsStatusCodeAndField(t *testing.T) {
	notFound, noMeta := errors.New("not found"), errors.New("no metadata")
	cases := []struct {
		err           error
		status        int
		code, msg, at string
	}{
		{fmt.Errorf("add: %w", domain.ModeError{Kind: domain.KindBook, Mode: domain.ModeDisabled}), http.StatusConflict, "kind_mode",
			"add: book is in disabled mode: lootarr does not change anything for it", ""},
		{fmt.Errorf("check: %w", domain.FieldError{Field: "isbn", Msg: "not an ISBN"}), http.StatusBadRequest, "invalid", "not an ISBN", "isbn"},
		{fmt.Errorf("get: %w", notFound), http.StatusNotFound, "not_found", "get: not found", "id"},
		{fmt.Errorf("add: %w", noMeta), http.StatusServiceUnavailable, "no_metadata", "add: no metadata", ""},
		{fmt.Errorf("delete: %w", domain.StorageAwayError{Folders: []domain.AwayFolder{{Path: "/tv", Reason: "is missing"}}}), http.StatusServiceUnavailable,
			"storage_away", "delete: waiting for storage: /tv is missing", ""},
		{errors.New("timeout"), http.StatusBadGateway, "upstream", "timeout", ""},
	}
	for _, c := range cases {
		w := httptest.NewRecorder()
		WriteLibraryErr(w, c.err, notFound, noMeta)
		var body ErrorBody
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if w.Code != c.status || body.Error.Code != c.code || body.Error.Message != c.msg || body.Error.Field != c.at {
			t.Fatalf("%v: %d %+v", c.err, w.Code, body.Error)
		}
	}
}
