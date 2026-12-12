// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package freesearch

import (
	"errors"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/domain"
)

func TestParseQuery(t *testing.T) {
	modes := domain.Modes(func(k domain.MediaKind) domain.KindMode {
		if k == domain.KindBook {
			return domain.ModeDisabled
		}
		return domain.ModeActive
	})
	known := func(k domain.ObjectKey) bool { return k == "fast" || k == "slow" }
	parse := func(raw string) (Query, error) {
		v, _ := url.ParseQuery(raw)
		return ParseQuery(v, modes, known)
	}
	q, err := parse("q=%20dockside%202026%20&kind=movie&cats=2000,2040&indexers=fast,slow")
	want := Query{Text: "dockside 2026", Kind: domain.KindMovie, Categories: []int{2000, 2040}, Indexers: []domain.ObjectKey{"fast", "slow"}}
	if err != nil || !reflect.DeepEqual(q, want) {
		t.Fatalf("%+v %v", q, err)
	}
	if q, err := parse("q=x"); err != nil || q.Kind != "" || q.Categories != nil || q.Indexers != nil {
		t.Fatalf("only the text is required: %+v %v", q, err)
	}
	if q, err := parse("q=" + strings.Repeat("語", MaxText)); err != nil || len([]rune(q.Text)) != MaxText {
		t.Fatalf("the limit counts characters: %v", err)
	}
	for raw, field := range map[string]string{
		"":                                      "q",
		"q=%20%20":                              "q",
		"q=" + strings.Repeat("a", 201):         "q",
		"q=x&kind=comic":                        "kind",
		"q=x&kind=book":                         "kind",
		"q=x&cats=999":                          "cats",
		"q=x&cats=9000":                         "cats",
		"q=x&cats=2000,abc":                     "cats",
		"q=x&cats=" + manyCats(MaxCategories+1): "cats",
		"q=x&indexers=fast,ghost":               "indexers",
	} {
		_, err := parse(raw)
		var fe *FieldError
		if !errors.As(err, &fe) || fe.Field != field {
			t.Errorf("%q: %v", raw, err)
		}
	}
	_, err = parse("q=x&indexers=fast,ghost")
	if !strings.Contains(err.Error(), "ghost") {
		t.Errorf("the unknown indexer is named: %v", err)
	}
	_, err = parse("q=x&kind=book")
	if !strings.Contains(err.Error(), "disabled") {
		t.Errorf("a disabled kind says so: %v", err)
	}
	if _, err := parse("q=x&cats=8999&cats=1000"); err != nil {
		t.Errorf("the edges of the standard range: %v", err)
	}
	if _, err := parse("q=x&cats=" + manyCats(MaxCategories)); err != nil {
		t.Errorf("as many categories as allowed: %v", err)
	}
}

func manyCats(n int) string {
	var b strings.Builder
	for i := range n {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString("2000")
	}
	return b.String()
}
