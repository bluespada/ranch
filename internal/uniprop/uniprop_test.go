package uniprop_test

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/bluespada/ranch/internal/uniprop"
)

func splitClusters(s string) []string {
	var out []string
	for len(s) > 0 {
		n, _ := uniprop.FirstCluster(s)
		if n <= 0 {
			out = append(out, s)
			break
		}
		out = append(out, s[:n])
		s = s[n:]
	}
	return out
}

func TestGraphemeBreakTest(t *testing.T) {
	file, err := os.Open("testdata/GraphemeBreakTest.txt")
	if err != nil {
		t.Fatalf("open GraphemeBreakTest.txt: %v", err)
	}
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	vectors := 0
	for scanner.Scan() {
		line := scanner.Text()
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) < 3 || fields[0] != "÷" {
			t.Fatalf("malformed vector: %q", line)
		}
		var runes []rune
		var breaks []bool
		for i := 1; i+1 < len(fields); i += 2 {
			v, err := strconv.ParseUint(fields[i], 16, 32)
			if err != nil {
				t.Fatalf("parse %q: %v", fields[i], err)
			}
			runes = append(runes, rune(v))
			breaks = append(breaks, fields[i+1] == "÷")
		}
		if fields[len(fields)-1] != "÷" {
			t.Fatalf("vector does not end in a break: %q", line)
		}
		var want []string
		var b strings.Builder
		for i, r := range runes {
			b.WriteRune(r)
			if i < len(breaks) && breaks[i] {
				want = append(want, b.String())
				b.Reset()
			}
		}
		if b.Len() > 0 {
			want = append(want, b.String())
		}
		var input strings.Builder
		for _, r := range runes {
			input.WriteRune(r)
		}
		got := splitClusters(input.String())
		if len(got) != len(want) {
			t.Fatalf("vector %q:\n got %q\nwant %q", line, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("vector %q cluster %d = %q, want %q", line, i, got[i], want[i])
			}
		}
		vectors++
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan GraphemeBreakTest.txt: %v", err)
	}
	if vectors == 0 {
		t.Fatal("no grapheme break vectors read")
	}
}

func TestStringWidthClusters(t *testing.T) {
	cases := []struct {
		name string
		text string
		want int
	}{
		{"ascii", "Hello", 5},
		{"empty", "", 0},
		{"cjk", "日本語", 6},
		{"combining", "e\u0301", 1},
		{"zwj family", "👨‍👩‍👧‍👦", 2},
		{"skin tone", "👍\U0001F3FB", 2},
		{"regional pair", "🇺🇸", 2},
		{"regional single", "🇺", 1},
		{"heart text", "\u2764", 1},
		{"heart emoji", "\u2764\uFE0F", 2},
		{"heart text selector", "\u2764\uFE0E", 1},
		{"keycap", "1\uFE0F\u20E3", 2},
		{"box drawing", "─", 1},
		{"wide emoji", "😀🚀", 4},
		{"combining wide base", "日\u0301", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := uniprop.StringWidth(tc.text); got != tc.want {
				t.Fatalf("StringWidth(%q) = %d, want %d", tc.text, got, tc.want)
			}
		})
	}
}

func TestRuneWidth(t *testing.T) {
	cases := []struct {
		r    rune
		want int
	}{
		{'a', 1},
		{' ', 1},
		{'\n', 0},
		{'\u0301', 0},
		{'\u200b', 0},
		{'日', 2},
		{'─', 1},
		{'😀', 2},
		{'⭐', 2},
		{'✅', 2},
		{'❌', 2},
		{'⬛', 2},
		{'🇺', 1},
		{'\u2764', 1},
		{'\U0001F3FB', 0},
		{'\uFE0F', 0},
	}
	for _, tc := range cases {
		if got := uniprop.RuneWidth(tc.r); got != tc.want {
			t.Fatalf("RuneWidth(%q) = %d, want %d", tc.r, got, tc.want)
		}
	}
}

func FuzzFirstCluster(f *testing.F) {
	seeds := []string{
		"",
		"hello",
		"e\u0301",
		"日",
		"👨‍👩‍👧‍👦",
		"👍\U0001F3FB",
		"🇺🇸🇺",
		"\r\n",
		"\x1b",
		"\xff",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		rest := s
		var rebuilt strings.Builder
		total := 0
		for len(rest) > 0 {
			n, w := uniprop.FirstCluster(rest)
			if n <= 0 || n > len(rest) {
				t.Fatalf("FirstCluster(%q) = %d, %d", rest, n, w)
			}
			if w < 0 {
				t.Fatalf("FirstCluster(%q) width = %d", rest, w)
			}
			if got := uniprop.StringWidth(rest[:n]); got != w {
				t.Fatalf("StringWidth(cluster %q) = %d, want %d", rest[:n], got, w)
			}
			rebuilt.WriteString(rest[:n])
			rest = rest[n:]
			total += w
		}
		if rebuilt.String() != s {
			t.Fatalf("rebuilt %q, want %q", rebuilt.String(), s)
		}
		if got := uniprop.StringWidth(s); got != total {
			t.Fatalf("StringWidth(%q) = %d, sum of clusters %d", s, got, total)
		}
	})
}
