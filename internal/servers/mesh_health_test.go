package servers

import (
	"context"
	"errors"
	"testing"
)

func TestHealthCancellationAtCapacity(t *testing.T) {
	s := New(nil, nil, nil, Config{}, nil)
	if cap(s.healthSlots) != 4 {
		t.Fatal(cap(s.healthSlots))
	}
	for range 4 {
		s.healthSlots <- struct{}{}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.MeshHealth(ctx, 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
