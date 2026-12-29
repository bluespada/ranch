package engine

import "testing"

func BenchmarkRequestResize(b *testing.B) {
	e := &Engine{resize: make(chan struct{}, 1)}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		e.RequestResize()
		<-e.resize
	}
}

func BenchmarkRequestResizeCoalesced(b *testing.B) {
	e := &Engine{resize: make(chan struct{}, 1)}
	e.resize <- struct{}{}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		e.RequestResize()
		if i%64 == 63 {
			<-e.resize
		}
	}
	if len(e.resize) != 0 {
		<-e.resize
	}
}
