package ranch_test

import (
	"fmt"
	"strings"
	"testing"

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
