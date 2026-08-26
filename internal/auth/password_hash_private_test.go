package auth

import (
	"sync"
	"testing"
)

func TestConcurrentPasswordHashesRemainIndependent(t *testing.T) {
	passwords := []string{"alpha-password-long", "beta-password-long"}
	hashes := make([]string, 2)
	errs := make([]error, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range passwords {
		wg.Add(1)
		go func(i int) { defer wg.Done(); <-start; hashes[i], errs[i] = HashPassword(passwords[i]) }(i)
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("hash %d: %v", i, err)
		}
	}
	if hashes[0] == hashes[1] {
		t.Fatalf("concurrent hashes collided: %q", hashes[0])
	}
	for i := range passwords {
		if err := VerifyPassword(hashes[i], passwords[i]); err != nil {
			t.Fatalf("own password %d rejected: %v", i, err)
		}
		if err := VerifyPassword(hashes[i], passwords[1-i]); err == nil {
			t.Fatalf("hash %d accepted other password", i)
		}
	}
}
