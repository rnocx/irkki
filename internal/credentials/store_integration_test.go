package credentials

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Explicitly opt in: this touches only one unique, synthetic test item, never
// existing credentials. A fresh process must retrieve it before it is removed.
func TestOSVaultPersistence(t *testing.T) {
	if os.Getenv("IRKKI_TEST_OS_KEYCHAIN") != "1" {
		t.Skip("set IRKKI_TEST_OS_KEYCHAIN=1 to exercise the OS vault")
	}
	store := OS{}
	value := strings.Repeat("irkki-synthetic-test-data-", 1200)
	if key := os.Getenv("IRKKI_TEST_KEYCHAIN_PROBE_KEY"); key != "" {
		actual, err := store.Get(key)
		if err != nil {
			t.Fatalf("fresh process cannot retrieve synthetic credential: %v", err)
		}
		if actual != value {
			t.Fatal("fresh process returned incorrect synthetic credential")
		}
		return
	}
	key := fmt.Sprintf("test-persistence-%d-%d", os.Getpid(), time.Now().UnixNano())
	if err := store.Set(key, "initial synthetic value"); err != nil {
		t.Fatalf("create synthetic credential: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Delete(key); err != nil {
			t.Errorf("remove synthetic credential: %v", err)
		}
	})
	if err := store.Set(key, value); err != nil {
		t.Fatalf("update synthetic credential: %v", err)
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command(binary, "-test.run=^TestOSVaultPersistence$", "-test.v")
	child.Env = append(os.Environ(), "IRKKI_TEST_KEYCHAIN_PROBE_KEY="+key)
	if output, err := child.CombinedOutput(); err != nil {
		t.Fatalf("credential persistence failed: %v\n%s", err, output)
	}
	if err := store.Delete(key); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted test credential still present: %v", err)
	}
}
