// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package schema

import (
	"fmt"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/internal/plugin"
	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func devicesField() Field {
	return Field{Key: "devices", Type: abi.TypeListEnum, Label: "Devices", MinItems: 1, MaxItems: 3,
		Options: []Option{{Value: "any", Label: "Any device", Exclusive: true},
			{Value: "ps5", Label: "PlayStation 5", Group: "Consoles"}, {Value: "xbox", Label: "Xbox", Group: "Consoles"},
			{Value: "appleTv", Label: "Apple TV", Group: "Apple"}},
		Default: []any{"any"}}
}

func paths(ps Problems) string {
	var out []string
	for _, p := range ps {
		out = append(out, p.String())
	}
	return strings.Join(out, "\n")
}

func TestListEnumSchemaAccepted(t *testing.T) {
	if ps := Check(Schema{Fields: []Field{devicesField()}}); len(ps) != 0 {
		t.Fatal(paths(ps))
	}
	// 200 options are allowed for list<enum> (enum stays at 100)
	f := Field{Key: "many", Type: abi.TypeListEnum, Label: "Many"}
	for i := range 200 {
		f.Options = append(f.Options, Option{Value: fmt.Sprintf("o%d", i), Label: "x"})
	}
	if ps := Check(Schema{Fields: []Field{f}}); len(ps) != 0 {
		t.Fatal(paths(ps))
	}
}

func TestListEnumSchemaRefused(t *testing.T) {
	long := strings.Repeat("g", 41)
	cases := map[string]struct {
		mutate func(*Field)
		path   string
	}{
		"too many options": {func(f *Field) {
			f.Options = nil
			for i := range 201 {
				f.Options = append(f.Options, Option{Value: fmt.Sprintf("o%d", i), Label: "x"})
			}
			f.Default = nil
		}, "fields[0].options"},
		"no options":          {func(f *Field) { f.Options, f.Default = nil, nil }, "fields[0].options"},
		"group too long":      {func(f *Field) { f.Options[1].Group = long }, "fields[0].options[1].group"},
		"group bidi":          {func(f *Field) { f.Options[1].Group = "a‮b" }, "fields[0].options[1].group"},
		"two exclusive":       {func(f *Field) { f.Options[2].Exclusive = true }, "fields[0].options"},
		"default not option":  {func(f *Field) { f.Default = []any{"ghost"} }, "fields[0].default"},
		"default not list":    {func(f *Field) { f.Default = "any" }, "fields[0].default"},
		"min above max":       {func(f *Field) { f.MinItems = 4 }, "fields[0].minItems"},
		"negative min":        {func(f *Field) { f.MinItems = -1 }, "fields[0].minItems"},
		"bad value":           {func(f *Field) { f.Options[0].Value = "Bad-value" }, "fields[0].options[0].value"},
		"duplicate value":     {func(f *Field) { f.Options[2].Value = "ps5" }, "fields[0].options[2].value"},
		"pattern not allowed": {func(f *Field) { f.Pattern = abi.PatternIdentifier }, "fields[0].pattern"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := devicesField()
			f.Options = append([]Option(nil), f.Options...)
			c.mutate(&f)
			ps := Check(Schema{Fields: []Field{f}})
			if !strings.Contains(paths(ps), c.path+":") {
				t.Fatalf("want a problem at %s, got:\n%s", c.path, paths(ps))
			}
		})
	}
}

func TestGroupAndExclusiveOnlyOnListEnum(t *testing.T) {
	f := Field{Key: "mode", Type: abi.TypeEnum, Label: "Mode", Options: []Option{{Value: "a", Label: "A", Group: "G"}, {Value: "b", Label: "B", Exclusive: true}}}
	got := paths(Check(Schema{Fields: []Field{f}}))
	if !strings.Contains(got, "fields[0].options[0].group:") || !strings.Contains(got, "fields[0].options[1].exclusive:") {
		t.Fatalf("got:\n%s", got)
	}
	f = Field{Key: "n", Type: abi.TypeListString, Label: "N", MinItems: 1}
	if got := paths(Check(Schema{Fields: []Field{f}})); !strings.Contains(got, "fields[0].minItems:") {
		t.Fatalf("minItems on list<string> accepted:\n%s", got)
	}
}

func TestListEnumValues(t *testing.T) {
	s := Schema{Fields: []Field{devicesField()}}
	cases := map[string]struct {
		v    any
		want string
	}{
		"one":            {[]any{"ps5"}, ""},
		"strings":        {[]string{"ps5", "appleTv"}, ""},
		"exclusive":      {[]any{"any"}, ""},
		"unknown":        {[]any{"ghost"}, "must be one of the listed options"},
		"exclusive+more": {[]any{"any", "ps5"}, "is chosen on its own"},
		"too few":        {[]any{}, "choose at least 1"},
		"too many":       {[]any{"ps5", "xbox", "appleTv", "ps5"}, "at most 3"},
		"duplicate":      {[]any{"ps5", "ps5"}, "listed twice"},
		"not a list":     {"ps5", "must be a list"},
		"not text":       {[]any{5.0}, "must be one of the listed options"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := paths(Validate(s, map[string]any{"devices": c.v}))
			if c.want == "" && got != "" || c.want != "" && !strings.Contains(got, c.want) {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestListEnumConvert(t *testing.T) {
	pf := PluginFields(Schema{Fields: []Field{devicesField()}})[0]
	if pf.Type != plugin.FieldList || len(pf.Options) != 4 || pf.Default != nil {
		t.Fatalf("%+v", pf)
	}
	if pf.Check("ps5") != nil || pf.Check("ghost") == nil {
		t.Error("entry check must accept options only")
	}
	vals := ModuleValues(Schema{Fields: []Field{devicesField()}}, nil)
	if fmt.Sprint(vals["devices"]) != "[any]" {
		t.Errorf("default not filled: %v", vals)
	}
}

func TestListEnumBounds(t *testing.T) {
	ok := []func(*Field){
		func(f *Field) { f.MaxItems = MaxItems },
		func(f *Field) { f.MinItems, f.MaxItems = 3, 3 },
		func(f *Field) { f.MinItems, f.MaxItems = 3, 0 },
		func(f *Field) { f.Options[1].Group = strings.Repeat("g", 40) },
	}
	for i, m := range ok {
		f := devicesField()
		f.Options = append([]Option(nil), f.Options...)
		f.Default = nil
		m(&f)
		if ps := Check(Schema{Fields: []Field{f}}); len(ps) != 0 {
			t.Errorf("case %d: %v", i, ps)
		}
	}
	bad := []func(*Field){
		func(f *Field) { f.MaxItems = -1 },
		func(f *Field) { f.MaxItems = MaxItems + 1 },
		func(f *Field) { f.MinItems, f.MaxItems = 2, 1 },
	}
	for i, m := range bad {
		f := devicesField()
		f.Default = nil
		m(&f)
		if ps := Check(Schema{Fields: []Field{f}}); len(ps) == 0 {
			t.Errorf("bad case %d accepted", i)
		}
	}
	f := devicesField()
	if got := paths(Validate(Schema{Fields: []Field{f}}, map[string]any{"devices": []any{"ps5", "xbox", "appleTv"}})); got != "" {
		t.Errorf("exactly maxItems is fine: %s", got)
	}
}

func TestListDefaultsStayOutOfConfigFields(t *testing.T) {
	s := Schema{Fields: []Field{
		{Key: "a", Type: abi.TypeListString, Label: "A", Default: []any{"x"}},
		{Key: "b", Type: abi.TypeListInt, Label: "B", Default: []any{1.0}},
		{Key: "c", Type: abi.TypeMap, Label: "C", Default: map[string]any{"k": "v"}},
		{Key: "d", Type: abi.TypeString, Label: "D", Default: "s"},
	}}
	pf := PluginFields(s)
	if pf[0].Default != nil || pf[1].Default != nil || pf[2].Default != nil || pf[3].Default != "s" {
		t.Fatalf("%+v", pf)
	}
}
