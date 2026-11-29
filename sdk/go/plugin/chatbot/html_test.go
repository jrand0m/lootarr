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

func lines(n int, text string) abi.ChatMessage {
	var m abi.ChatMessage
	for i := 0; i < n; i++ {
		m.Lines = append(m.Lines, []abi.ChatSpan{{Text: text}})
	}
	return m
}

func TestHTMLKeepsLinesUpToAnExactFit(t *testing.T) {
	long := strings.Repeat("a", 8) // three of them need 26 characters
	// one line, a newline and "… and 2 more" are exactly 21 characters
	if got, cut := HTML(lines(3, long), 21); got != long+"\n… and 2 more" || cut != 2 {
		t.Fatalf("%q %d", got, cut)
	}
	// with one character less the more line no longer fits: the first line ends with "…"
	if got, cut := HTML(lines(3, long), 20); got != long+"…" || cut != 3 {
		t.Fatalf("%q %d", got, cut)
	}
	// four lines and "… and 2 more" fill 48 exactly; the count's digits matter
	if got, cut := HTML(lines(6, long), 48); cut != 2 || !strings.HasSuffix(got, "… and 2 more") {
		t.Fatalf("%q %d", got, cut)
	}
	if _, cut := HTML(abi.ChatMessage{}, 10); cut != 0 {
		t.Fatal("nothing was cut from an empty message")
	}
}

func TestHTMLCutsInsideAndBetweenSpans(t *testing.T) {
	if got, _ := HTML(msg([]abi.ChatSpan{{Text: "long text"}}), 1); got != "…" {
		t.Fatalf("limit 1: %q", got)
	}
	exact := msg([]abi.ChatSpan{{Text: "abcd", Style: abi.StyleBold}, {Text: "zz", Style: abi.StyleBold}})
	if got, _ := HTML(exact, 5); got != "<b>abcd</b>…" {
		t.Fatalf("a span that fills the room ends the text: %q", got)
	}
	room := msg([]abi.ChatSpan{{Text: "abc", Style: abi.StyleBold}, {Text: "zzz", Style: abi.StyleBold}})
	if got, _ := HTML(room, 5); got != "<b>abc</b><b>z</b>…" {
		t.Fatalf("one character of room is used: %q", got)
	}
}
