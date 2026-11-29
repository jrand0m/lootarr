package chatbot

import (
	"strings"
	"testing"

	"github.com/jrand0m/lootarr/sdk/go/abi"
)

func msg(lines ...[]abi.ChatSpan) abi.ChatMessage { return abi.ChatMessage{Lines: lines} }

func TestHTMLEscapesEveryTextAndOnlyEmitsItsOwnTags(t *testing.T) {
	m := msg(
		[]abi.ChatSpan{{Text: "Dune <b>&</b> \"x\"", Style: abi.StyleBold}, {Text: " 50%"}},
		[]abi.ChatSpan{{Text: "<a href=x>y</a>", Style: abi.StyleItalic}, {Text: "<script>", Style: abi.StyleCode}},
		[]abi.ChatSpan{{Text: "odd", Style: "<u>"}},
	)
	got, cut := HTML(m, 4096)
	want := "<b>Dune &lt;b&gt;&amp;&lt;/b&gt; &quot;x&quot;</b> 50%\n<i>&lt;a href=x&gt;y&lt;/a&gt;</i><code>&lt;script&gt;</code>\nodd"
	if got != want || cut != 0 {
		t.Fatalf("got %q cut %d", got, cut)
	}
}

func TestHTMLCutsWholeLinesToTheLimit(t *testing.T) {
	m := msg([]abi.ChatSpan{{Text: "first"}}, []abi.ChatSpan{{Text: strings.Repeat("x", 30)}}, []abi.ChatSpan{{Text: "third"}})
	got, cut := HTML(m, 30)
	if got != "first\n… and 2 more" || cut != 2 {
		t.Fatalf("got %q cut %d", got, cut)
	}
	if got, cut := HTML(msg([]abi.ChatSpan{{Text: strings.Repeat("y", 50)}}), 20); len([]rune(got)) > 20 || cut != 1 {
		t.Fatalf("one long line: %q %d", got, cut)
	}
}

func TestHTMLCountsVisibleCharacters(t *testing.T) {
	// "&" is one visible character even though it is sent as "&amp;".
	m := msg([]abi.ChatSpan{{Text: strings.Repeat("&", 10), Style: abi.StyleBold}})
	if got, cut := HTML(m, 10); cut != 0 || got != "<b>"+strings.Repeat("&amp;", 10)+"</b>" {
		t.Fatalf("got %q cut %d", got, cut)
	}
}

func TestHTMLEmptyMessageIsAPlaceholder(t *testing.T) {
	if got, _ := HTML(abi.ChatMessage{}, 100); got != "…" {
		t.Fatalf("got %q", got)
	}
}
