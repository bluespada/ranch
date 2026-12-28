package ranch_test

import (
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/rentest"
)

type inlineListApp struct {
	count int
}

func (a inlineListApp) Render() ranch.Element {
	return ranch.ListView{
		Count:     a.count,
		RowHeight: 1,
		Order:     ranch.OrderDesc,
		Row: func(i int) ranch.Element {
			return ranch.Text{Child: fmt.Sprintf("r%04d", i)}
		},
	}
}

type inlineRowsApp struct {
	rows *ranch.Store[[]string]
}

func (a inlineRowsApp) Render() ranch.Element {
	rows := ranch.Use(a.rows, func(v *[]string) []string { return *v })
	return ranch.ListView{
		Count: len(rows),
		Row: func(i int) ranch.Element {
			return ranch.Text{Child: rows[i]}
		},
	}
}

func TestShouldLayInlineListRowsOutInOrderWithoutTheVirtualWindow(t *testing.T) {
	rows := ranch.NewStore([]string{"aaaa", "bbbb", "cccc"})
	term := &recordingTerminal{width: 6, height: 10}
	in, _ := io.Pipe()
	rt, err := ranch.New(ranch.Options{In: in, Out: term, ScreenMode: ranch.InlineRenderer, DisableMouse: true})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- rt.Render(inlineRowsApp{rows: rows}) }()
	waitFrames(t, rt, 0)
	if !strings.Contains(plainOutput(term.String()), "cccc") {
		t.Fatalf("output = %q, want every row", plainOutput(term.String()))
	}

	rows.Set([]string{"aaaa aaaa", "bbbb", "cccc"})
	rt.Wake()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && strings.Count(plainOutput(term.String()), "aaaa") != 2 {
		time.Sleep(5 * time.Millisecond)
	}
	rt.Quit()
	if err := <-done; err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	clean := plainOutput(term.String())
	order := []string{"aaaa", "aaaa", "bbbb", "cccc"}
	rest := clean
	for _, want := range order {
		at := strings.Index(rest, want)
		if at < 0 {
			t.Fatalf("output = %q, want %q in order", clean, want)
		}
		rest = rest[at+len(want):]
	}
}

// plainOutput drops the escape sequences so a test can look for the text the
// terminal was sent.
func plainOutput(out string) string {
	var b strings.Builder
	for i := 0; i < len(out); {
		if out[i] != 0x1b {
			b.WriteByte(out[i])
			i++
			continue
		}
		if i+1 < len(out) && out[i+1] == '[' {
			i += 2
			for i < len(out) && (out[i] < 0x40 || out[i] > 0x7e) {
				i++
			}
			i++
			continue
		}
		i += 2
	}
	return b.String()
}

func TestShouldDropTheEarliestRowsWhenAnInlineListExceedsTheFrameLimit(t *testing.T) {
	const count = 2200
	h := rentest.Render(t, inlineListApp{count: count}, rentest.Size{Width: 6, Height: 4})
	defer h.Close()

	want := fmt.Sprintf("r%04d", count-1)
	if !h.WaitText(want) {
		t.Fatalf("screen = %q, want the newest row %q", h.Text(), want)
	}
	if strings.Contains(h.Text(), "r0000") {
		t.Fatalf("screen = %q, want the earliest rows dropped", h.Text())
	}
}
