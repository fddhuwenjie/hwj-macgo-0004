package store

import (
	"testing"

	"railservice/internal/domain"
)

func TestMemoryStoreBasic(t *testing.T) {
	s := NewMemoryStore()
	b := &domain.Batch{ID: "b1", Code: "B001", StandardVersion: "v1"}
	if err := s.CreateBatch(b); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetBatch("b1"); err != nil {
		t.Fatal(err)
	}
}
