package luapattern

import (
	"context"
	"strings"
	"testing"
)

func TestFindHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Find(ctx, ".", []byte("abc"), 0, -1); err == nil || !strings.Contains(err.Error(), "context canceled") {
		t.Fatalf("cancelled matching returned %v", err)
	}
}

func TestFindBoundsBacktracking(t *testing.T) {
	_, err := Find(context.Background(), strings.Repeat("a*", 20)+"b", []byte(strings.Repeat("a", 100)), 0, -1)
	if err == nil || !strings.Contains(err.Error(), "limit exceeded") {
		t.Fatalf("pathological matching returned %v", err)
	}
}
