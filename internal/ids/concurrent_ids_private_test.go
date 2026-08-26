package ids

import (
	"strings"
	"sync"
	"testing"
)

func TestConcurrentIdentifiersUseIndependentEncodingStorage(t *testing.T) {
	const count = 32
	values := make([]string, count)
	errs := make([]error, count)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(i int) { defer wg.Done(); <-start; values[i], errs[i] = New("specimen") }(i)
	}
	close(start)
	wg.Wait()
	seen := map[string]struct{}{}
	for i, value := range values {
		if errs[i] != nil {
			t.Fatalf("new id %d: %v", i, errs[i])
		}
		if !strings.HasPrefix(value, "specimen_") || len(value) != len("specimen_")+32 {
			t.Fatalf("malformed concurrent id %d: %q", i, value)
		}
		if _, exists := seen[value]; exists {
			t.Fatalf("duplicate concurrent id: %q", value)
		}
		seen[value] = struct{}{}
	}
}
