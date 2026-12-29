package engine

import "testing"

func BenchmarkRequestResizeNormal(b *testing.B) {
	e := &Engine{manualResize: make(chan struct{}, 1)}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		e.ResizeNotifier()
		<-e.manualResize
	}
}

func BenchmarkRequestResizeForced(b *testing.B) {
	e := &Engine{manualResize: make(chan struct{}, 1)}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		e.RequestForcedResize()
		<-e.manualResize
		e.forcedResize.Store(false)
	}
}

func BenchmarkRequestResizeCoalesced(b *testing.B) {
	e := &Engine{manualResize: make(chan struct{}, 1)}
	e.manualResize <- struct{}{}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		e.RequestForcedResize()
		if i%64 == 63 {
			<-e.manualResize
			e.forcedResize.Store(false)
		}
	}
	if len(e.manualResize) != 0 {
		<-e.manualResize
	}
}
