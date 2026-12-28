package ranch_test

import (
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/bluespada/ranch"
)

type benchInlineApp struct {
	rows *ranch.Store[[]string]
}

func (a benchInlineApp) Render() ranch.Element {
	rows := ranch.Use(a.rows, func(v *[]string) []string { return *v })
	return ranch.ListView{
		Count: len(rows),
		Row: func(i int) ranch.Element {
			return ranch.Text{Child: rows[i]}
		},
	}
}

func BenchmarkInlineTranscriptAppend(b *testing.B) {
	const count = 45000
	rows := make([]string, count)
	for i := range rows {
		rows[i] = fmt.Sprintf("row %05d transcript line text %s", i, strings.Repeat("x", 40))
	}
	store := ranch.NewStore(rows)
	in, _ := io.Pipe()
	rt, err := ranch.New(ranch.Options{In: in, Out: &discardTerminal{120, 40}, ScreenMode: ranch.InlineRenderer, DisableMouse: true})
	if err != nil {
		b.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- rt.Render(benchInlineApp{rows: store}) }()
	for rt.Frames() == 0 {
		time.Sleep(time.Millisecond)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		next := append(rows[:len(rows):len(rows)], fmt.Sprintf("appended %d", i))
		rows = next
		base := rt.Frames()
		store.Set(rows)
		rt.Wake()
		for rt.Frames() <= base {
			time.Sleep(100 * time.Microsecond)
		}
	}
	b.StopTimer()
	rt.Quit()
	if err := <-done; err != nil {
		b.Fatal(err)
	}
}

func BenchmarkInlineTranscriptChange(b *testing.B) {
	const count = 45000
	rows := make([]string, count)
	for i := range rows {
		rows[i] = fmt.Sprintf("row %05d transcript line text %s", i, strings.Repeat("x", 40))
	}
	store := ranch.NewStore(rows)
	in, _ := io.Pipe()
	rt, err := ranch.New(ranch.Options{In: in, Out: &discardTerminal{120, 40}, ScreenMode: ranch.InlineRenderer, DisableMouse: true})
	if err != nil {
		b.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- rt.Render(benchInlineApp{rows: store}) }()
	for rt.Frames() == 0 {
		time.Sleep(time.Millisecond)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		next := append([]string(nil), rows...)
		next[count-1] = fmt.Sprintf("changed %d", i)
		rows = next
		base := rt.Frames()
		store.Set(rows)
		rt.Wake()
		for rt.Frames() <= base {
			time.Sleep(100 * time.Microsecond)
		}
	}
	b.StopTimer()
	rt.Quit()
	if err := <-done; err != nil {
		b.Fatal(err)
	}
}
