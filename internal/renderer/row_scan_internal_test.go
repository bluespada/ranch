package renderer

import (
	"testing"

	"github.com/bluespada/ranch/internal/sheep"
	"github.com/bluespada/ranch/pkg/style"
)

func TestWriterShouldScanRowBoundsOnTheWorkerPool(t *testing.T) {
	previous := NewBuffer(4, 64)
	next := NewBuffer(4, 64)
	next.Set(1, 5, 'a', style.Style{})
	next.Set(2, 63, 'b', style.Style{})
	pool := sheep.NewPool(4)
	defer pool.Close()
	writer := NewWriter(nil, false)
	writer.SetPool(pool)

	writer.scanRowBounds(previous, next, 0)

	if writer.boundsFirst[0] != -1 || writer.boundsLast[0] != -1 {
		t.Fatalf("row 0 bounds = (%d, %d), want (-1, -1)", writer.boundsFirst[0], writer.boundsLast[0])
	}
	if writer.boundsFirst[5] != 1 || writer.boundsLast[5] != 1 {
		t.Fatalf("row 5 bounds = (%d, %d), want (1, 1)", writer.boundsFirst[5], writer.boundsLast[5])
	}
	if writer.boundsFirst[63] != 2 || writer.boundsLast[63] != 2 {
		t.Fatalf("row 63 bounds = (%d, %d), want (2, 2)", writer.boundsFirst[63], writer.boundsLast[63])
	}
}
