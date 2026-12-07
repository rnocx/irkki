//go:build darwin

package credentials

import (
	"bytes"
	"testing"
	"unsafe"
)

// Exercise native framework loading/data conversion without creating, reading,
// or deleting any user Keychain item. Vault lifecycle uses fakes in other tests.
func TestNativeKeychainFrameworkAndLongData(t *testing.T) {
	a, err := nativeAPI()
	if err != nil {
		t.Fatal(err)
	}
	q, free, err := a.query("test-identity-only")
	if err != nil {
		t.Fatal(err)
	}
	defer free()
	copy := a.copyKey(0, 0, a.keys["kSecAttrAccount"])
	if copy == 0 {
		t.Fatal("cannot copy query key")
	}
	defer a.release(copy)
	if a.lookup(q, copy) == 0 || a.lookup(q, copy) != a.lookup(q, a.keys["kSecAttrAccount"]) {
		t.Fatal("query does not compare CoreFoundation keys by value")
	}
	if q == 0 {
		t.Fatal("empty query")
	}
	input := bytes.Repeat([]byte("long-token-data"), 2048)
	data := a.dataNew(0, &input[0], int64(len(input)))
	if data == 0 {
		t.Fatal("empty native data")
	}
	defer a.release(data)
	if a.dataLen(data) != int64(len(input)) {
		t.Fatal("native data truncated")
	}
	actual := unsafe.Slice((*byte)(a.dataBytes(data)), len(input))
	if !bytes.Equal(actual, input) {
		t.Fatal("long token conversion changed data")
	}
}
