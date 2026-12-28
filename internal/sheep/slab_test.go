package sheep

import (
	"errors"
	"testing"
	"unsafe"
)

func TestSlabShouldReturnZeroedAlignedNonOverlappingRegions(t *testing.T) {
	slab, err := NewSlab(64)
	if err != nil {
		t.Fatalf("NewSlab() error = %v, want nil", err)
	}
	defer func() { _ = slab.Close() }()

	first, firstErr := slab.Alloc(8)
	first[0] = 'a'
	second, secondErr := slab.Alloc(8)

	if firstErr != nil || secondErr != nil {
		t.Fatalf("Alloc() errors = %v, %v, want nil", firstErr, secondErr)
	}
	if first[0] != 'a' {
		t.Fatalf("first[0] = %q, want 'a'", first[0])
	}
	if second[0] != 0 || second[7] != 0 {
		t.Fatalf("second region = [%d, ..., %d], want zeroed", second[0], second[7])
	}
	if uintptr(unsafe.Pointer(&first[0]))%8 != 0 || uintptr(unsafe.Pointer(&second[0]))%8 != 0 {
		t.Fatal("Alloc() returned a region that is not 8-byte aligned")
	}
	if &first[0] == &second[0] {
		t.Fatal("Alloc() returned overlapping regions")
	}
}

func TestSlabShouldReturnErrSlabFullWhenCapacityIsExceeded(t *testing.T) {
	slab, err := NewSlab(16)
	if err != nil {
		t.Fatalf("NewSlab() error = %v, want nil", err)
	}
	defer func() { _ = slab.Close() }()

	_, exactErr := slab.Alloc(16)
	_, overErr := slab.Alloc(1)
	_, negativeErr := slab.Alloc(-1)

	if exactErr != nil {
		t.Fatalf("Alloc(16) error = %v, want nil", exactErr)
	}
	if overErr != ErrSlabFull {
		t.Fatalf("Alloc(1) error = %v, want ErrSlabFull", overErr)
	}
	if negativeErr != ErrSlabFull {
		t.Fatalf("Alloc(-1) error = %v, want ErrSlabFull", negativeErr)
	}
	if !errors.Is(overErr, ErrSlabFull) {
		t.Fatal("errors.Is(overErr, ErrSlabFull) = false, want true")
	}
}

func TestSlabShouldResetAndZeroReusedMemory(t *testing.T) {
	slab, err := NewSlab(16)
	if err != nil {
		t.Fatalf("NewSlab() error = %v, want nil", err)
	}
	defer func() { _ = slab.Close() }()

	first, _ := slab.Alloc(16)
	first[0] = 'z'
	slab.Reset()
	reused, reuseErr := slab.Alloc(16)

	if reuseErr != nil {
		t.Fatalf("Alloc() after Reset() error = %v, want nil", reuseErr)
	}
	if slab.Used() != 16 {
		t.Fatalf("Used() = %d, want 16", slab.Used())
	}
	if reused[0] != 0 {
		t.Fatalf("reused[0] = %d, want zeroed memory", reused[0])
	}
}

func TestSlabShouldRejectAllocAfterCloseAndCloseIdempotently(t *testing.T) {
	slab, err := NewSlab(16)
	if err != nil {
		t.Fatalf("NewSlab() error = %v, want nil", err)
	}

	firstClose := slab.Close()
	secondClose := slab.Close()
	_, allocErr := slab.Alloc(1)

	if firstClose != nil || secondClose != nil {
		t.Fatalf("Close() errors = %v, %v, want nil", firstClose, secondClose)
	}
	if allocErr != ErrSlabFull {
		t.Fatalf("Alloc() after Close() error = %v, want ErrSlabFull", allocErr)
	}
	if slab.Used() != 0 {
		t.Fatalf("Used() = %d after Close(), want 0", slab.Used())
	}
}
