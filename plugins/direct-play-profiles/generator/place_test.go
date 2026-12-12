// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

package generator

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

// livingRoom: Living room, a 1080p TV without HDR, an Apple TV 4K (1st
// gen) with Plex and a HomePod pair, at most 10 GB per movie and 3 GB per
// episode, upgrades until good enough.
func livingRoom() map[string]any {
	return map[string]any{"g1Name": "Living room", "g1Screen": "tv1080", "g1Devices": []any{"appleTv4kGen1"}, "g1App": "plex",
		"g1Sound": "homePodPair", "g1Sizes": []any{"medium"}, "g1MovieGB": 10.0, "g1EpisodeGB": 3.0, "g1Upgrades": "goodEnough"}
}

func with(base map[string]any, kv ...any) map[string]any {
	out := map[string]any{}
	for k, v := range base {
		out[k] = v
	}
	for i := 0; i+1 < len(kv); i += 2 {
		out[kv[i].(string)] = kv[i+1]
	}
	return out
}

func format(d abi.Declaration, key string) (abi.FormatDecl, bool) {
	i := slices.IndexFunc(d.Formats, func(f abi.FormatDecl) bool { return f.Key == key })
	if i < 0 {
		return abi.FormatDecl{}, false
	}
	return d.Formats[i], true
}

func score(p abi.ProfileDecl, key string) (abi.ScoreDecl, bool) {
	i := slices.IndexFunc(p.Scores, func(s abi.ScoreDecl) bool { return s.Format == key })
	if i < 0 {
		return abi.ScoreDecl{}, false
	}
	return p.Scores[i], true
}

func TestLivingRoomProfile(t *testing.T) {
	d := generate(t, livingRoom())
	if len(d.Profiles) != 1 {
		t.Fatalf("profiles %d", len(d.Profiles))
	}
	p := d.Profiles[0]
	if p.Name != "Medium · Living room" || !p.Upgrades || p.Cutoff != "1080p WEB/Bluray" || p.CutoffScore != ScorePlaysOn {
		t.Fatalf("profile %+v", p)
	}
	for _, g := range p.Groups {
		if strings.Contains(g.Name, "2160") {
			t.Fatal("no 4K group")
		}
	}
	if p.Ceilings == nil || p.Ceilings.Movie != 10 || p.Ceilings.Episode != 3 {
		t.Fatalf("ceilings %+v", p.Ceilings)
	}
	for _, s := range p.Sizes {
		if s.Max > 66.6 || s.Preferred > s.Max || s.Min >= s.Max {
			t.Errorf("size %+v over 3 GB / 45 min", s)
		}
	}
	hdr, _ := format(d, "g1nohdr")
	if !reflect.DeepEqual(hdr.Conditions[0].Values, []string{"hdr10", "hdr10+", "hlg"}) {
		t.Errorf("HDR reject %+v", hdr.Conditions)
	}
	if _, ok := format(d, "g1nodv"); !ok {
		t.Error("Dolby Vision without HDR10 is rejected")
	}
	file, _ := format(d, "g1nofile")
	if slices.Contains(file.Conditions[0].Values, "mkv") || !slices.Contains(file.Conditions[0].Values, "iso") {
		t.Errorf("MKV plays through Plex: %+v", file.Conditions)
	}
	video, _ := format(d, "g1novideo")
	if !slices.Contains(video.Conditions[0].Values, "av1") {
		t.Errorf("AV1 rejected: %+v", video.Conditions)
	}
	sound, ok := format(d, "g1nosound")
	if ok && slices.ContainsFunc(sound.Conditions[0].Values, func(v string) bool { return v == "truehd" || v == "dts" }) {
		t.Errorf("TrueHD and DTS are a penalty, not a reject: %+v", sound.Conditions)
	}
	conv, _ := format(d, "g1convsound")
	if !slices.Contains(conv.Conditions[0].Values, "truehd") || !slices.Contains(conv.Conditions[0].Values, "dts-hd") || slices.Contains(conv.Conditions[0].Values, "eac3") {
		t.Errorf("converted sound %+v", conv.Conditions)
	}
	surround, _ := format(d, "g1surround")
	if !reflect.DeepEqual(surround.Conditions[0].Values, []string{"ac3", "eac3"}) || !surround.Conditions[1].Required {
		t.Errorf("surround %+v", surround.Conditions)
	}
	atmos, _ := format(d, "g1atmos")
	if atmos.Conditions[0].Pattern != `\batmos\b` || atmos.Conditions[1].Values[0] != "eac3" {
		t.Errorf("atmos %+v", atmos.Conditions)
	}
	for key, want := range map[string]int{"g1convsound": ScorePenalty, "g1surround": ScorePrefer, "g1atmos": ScorePrefer, "g1playson": ScorePlaysOn} {
		if s, ok := score(p, key); !ok || s.Score != want || s.Reject {
			t.Errorf("score %s %+v", key, s)
		}
	}
	lines := strings.Join(d.Summary, "\n")
	for _, want := range []string{
		"4K releases are skipped: your screen shows up to 1080p",
		"HDR and Dolby Vision releases are skipped: your screen shows SDR only",
		"Surround and Dolby Atmos play through 2× HomePod, stereo pair",
		"DTS, DTS-HD, DTS:X and Dolby TrueHD play after Plex converts the sound; releases with Dolby Digital are preferred",
		"MKV, AVI and MPEG-TS files play after Plex repackages them on your server; nothing is converted",
		"At most 10 GB per movie (about 5 GB per hour) and 3 GB per episode",
		"Upgrades: until good enough: one file at the top quality that plays directly, then stop",
	} {
		if !strings.Contains(lines, want) {
			t.Errorf("summary lacks %q:\n%s", want, lines)
		}
	}
	if len(d.Warnings) != 0 && slices.ContainsFunc(d.Warnings, func(w abi.Warning) bool { return strings.Contains(w.Text, "MKV") }) {
		t.Errorf("no MKV warning with Plex: %v", d.Warnings)
	}
	chain := d.Explain[slices.IndexFunc(d.Explain, func(s abi.Section) bool { return s.Title == "Living room: playback chain" })]
	if !reflect.DeepEqual(chain.Lines, []string{"Screen: 1080p TV, no HDR", "Player app: Plex", "Sound: 2× HomePod, stereo pair"}) {
		t.Errorf("chain %v", chain.Lines)
	}
}

func TestUpgradePolicies(t *testing.T) {
	never := generate(t, with(livingRoom(), "g1Upgrades", "never")).Profiles[0]
	keep := generate(t, with(livingRoom(), "g1Upgrades", "keepImproving")).Profiles[0]
	if never.Upgrades || !keep.Upgrades || keep.CutoffScore != ScorePlaysOn+2*ScorePrefer || never.CutoffScore != ScorePlaysOn {
		t.Fatalf("never %v keep %v/%d", never.Upgrades, keep.Upgrades, keep.CutoffScore)
	}
	d := generate(t, with(livingRoom(), "g1Upgrades", "keepImproving", "g1Sound", "homePodMiniPair"))
	if d.Profiles[0].CutoffScore != ScorePlaysOn {
		t.Fatalf("no bonus to chase in stereo: %d", d.Profiles[0].CutoffScore)
	}
	lines := strings.Join(generate(t, with(livingRoom(), "g1Upgrades", "never")).Summary, "\n")
	if !strings.Contains(lines, "Upgrades: never") || !strings.Contains(strings.Join(d.Summary, "\n"), "keep improving") {
		t.Fatal("upgrade lines")
	}
	if !strings.Contains(strings.Join(d.Summary, "\n"), "Sound plays in stereo through 2× HomePod mini; surround releases still play") {
		t.Fatalf("stereo line: %v", d.Summary)
	}
}

func TestLegacyGroupTakesSizesAndUpgrades(t *testing.T) {
	d := generate(t, map[string]any{"g1Devices": []any{"ps5"}, "g1Sizes": []any{"high"}, "g1MovieGB": 20.0, "g1Upgrades": "never"})
	p := d.Profiles[0]
	if p.Upgrades || p.Ceilings == nil || p.Ceilings.Movie != 20 || p.Ceilings.Episode != 0 {
		t.Fatalf("%+v", p)
	}
	for _, s := range p.Sizes {
		if s.Max > 166.6 {
			t.Errorf("20 GB / 120 min: %+v", s)
		}
	}
	if _, ok := format(d, "g1convsound"); ok {
		t.Fatal("no chain formats without a chain")
	}
}

func TestManualEntriesMatchPresets(t *testing.T) {
	preset := generate(t, livingRoom())
	manual := generate(t, with(livingRoom(), "g1Screen", "manual", "g1ScreenRes", "p1080", "g1ScreenHdr", []any{},
		"g1Sound", "manual", "g1SoundChannels", "surround71", "g1SoundDecode", []any{"atmos", "dtsHd", "bogus"}))
	if !reflect.DeepEqual(preset.Formats, manual.Formats) || !reflect.DeepEqual(preset.Profiles, manual.Profiles) {
		t.Fatal("a manual 1080p SDR screen and 7.1 Atmos sound make the same rules")
	}
	if !strings.Contains(strings.Join(manual.Summary, "\n"), "through your sound system") {
		t.Fatalf("summary %v", manual.Summary)
	}
	hdr := generate(t, with(livingRoom(), "g1Screen", "manual", "g1ScreenRes", "p2160", "g1ScreenHdr", []any{"hdr10"}, "g1Devices", []any{"appleTv4kGen2"}))
	if slices.ContainsFunc(hdr.Profiles[0].Groups, func(g abi.GroupDecl) bool { return strings.Contains(g.Name, "2160") }) {
		t.Fatal("medium stays at 1080p")
	}
	if f, _ := format(hdr, "g1nohdr"); slices.Contains(f.Conditions[0].Values, "hdr10") {
		t.Fatalf("HDR10 screen: %+v", f)
	}
	if !strings.Contains(strings.Join(hdr.Summary, "\n"), "HLG and Dolby Vision without HDR10 (profile 5) releases are skipped: your screen does not show them") {
		t.Fatalf("partial HDR line: %v", hdr.Summary)
	}
	def := generate(t, with(livingRoom(), "g1Screen", "manual", "g1Sound", "manual"))
	if def.Profiles[0].Ceilings == nil || strings.Contains(strings.Join(def.Summary, "\n"), "Surround plays") {
		t.Fatal("manual defaults: 1080p, stereo")
	}
}

func TestChainSettingsErrors(t *testing.T) {
	cases := map[string]struct {
		settings map[string]any
		field    string
	}{
		"unknown screen": {with(livingRoom(), "g1Screen", "tv8k"), "g1Screen"},
		"unknown app":    {with(livingRoom(), "g1App", "vlc"), "g1App"},
		"unknown sound":  {with(livingRoom(), "g1Sound", "bose"), "g1Sound"},
		"manual app":     {with(livingRoom(), "g1App", "manual"), "g1App"},
		"bad override":   {with(livingRoom(), "g1Overrides", []any{"container/mkv=sometimes"}), "g1Overrides"},
	}
	for name, c := range cases {
		groups, err := Groups(c.settings)
		if err == nil {
			_, err = Generate(shipped(t), tiers(t), groups, host(t))
		}
		var fe FieldError
		if !asField(err, &fe) || fe.Field != c.field {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestOverridesInTheExplanationAndNoMKVWarning(t *testing.T) {
	d := generate(t, with(livingRoom(), "g1App", "boxPlayer", "g1Overrides", []any{"audio/dts=supported"}))
	if !slices.ContainsFunc(d.Warnings, func(w abi.Warning) bool { return strings.HasPrefix(w.Text, "MKV files are skipped") }) {
		t.Fatalf("warnings %v", d.Warnings)
	}
	chain := d.Explain[slices.IndexFunc(d.Explain, func(s abi.Section) bool { return strings.HasSuffix(s.Title, "playback chain") })]
	if !slices.Contains(chain.Lines, "DTS: supported (set by you)") {
		t.Fatalf("chain %v", chain.Lines)
	}
	unset := generate(t, with(livingRoom(), "g1Screen", "unset", "g1Sound", "unset", "g1App", "plex"))
	if unset.Profiles[0].Ceilings == nil || strings.Contains(strings.Join(unset.Summary, "\n"), "screen shows") {
		t.Fatal("app alone: no screen lines")
	}
}

func TestPerMinuteCapAndCapSizes(t *testing.T) {
	cases := []struct {
		movie, episode, want float64
	}{{10, 3, 66.6}, {10, 0, 83.3}, {0, 3, 66.6}, {12, 10, 100}}
	for _, c := range cases {
		if got := perMinuteCap(ChainSettings{MovieGB: c.movie, EpisodeGB: c.episode}); got != c.want {
			t.Errorf("%v/%v: %v", c.movie, c.episode, got)
		}
	}
	sizes := []abi.SizeDecl{{Min: 25, Preferred: 50, Max: 67}, {Min: 70, Preferred: 80, Max: 90}, {Min: 1, Preferred: 2, Max: 3}}
	capSizes(sizes, 60)
	want := []abi.SizeDecl{{Min: 25, Preferred: 50, Max: 60}, {Min: 30, Preferred: 60, Max: 60}, {Min: 1, Preferred: 2, Max: 3}}
	if !reflect.DeepEqual(sizes, want) {
		t.Fatalf("%+v", sizes)
	}
}
