package ranch_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/bluespada/ranch"
	"github.com/bluespada/ranch/pkg/rentest"
)

type inlineRowsBenchApp struct {
	rows *ranch.Store[[]string]
}

func (a inlineRowsBenchApp) Render() ranch.Element {
	rows := ranch.Use(a.rows, func(v *[]string) []string { return *v })
	return ranch.ListView{
		Count: len(rows),
		Row: func(i int) ranch.Element {
			return ranch.Text{Child: rows[i]}
		},
	}
}

func TestInlineTranscriptAppendOutput(t *testing.T) {
	rows := make([]string, 40)
	for i := range rows {
		rows[i] = fmt.Sprintf("row %02d", i)
	}
	store := ranch.NewStore(rows)
	h := rentest.Render(t, inlineRowsBenchApp{rows: store}, rentest.Size{Width: 20, Height: 10})
	defer h.Close()
	if !h.WaitText("row 39") {
		t.Fatalf("screen = %q, want row 39", h.Text())
	}
	for i := 0; i < 5; i++ {
		rows = append(rows, fmt.Sprintf("row %02d", len(rows)))
		store.Set(rows)
	}
	if !h.WaitText("row 44") {
		t.Fatalf("screen = %q, want row 44 after appends", h.Text())
	}
	text := h.Text()
	if !strings.Contains(text, "row 44") {
		t.Fatalf("screen = %q, want the appended row", text)
	}
}
