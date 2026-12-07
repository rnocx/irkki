//go:build darwin

package credentials

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"github.com/ebitengine/purego"
	"strings"
	"sync"
	"unsafe"
)

// Native Security.framework calls also work in CGO-disabled terminal builds.
// Secrets never enter command arguments, temporary files or a shell.
type keychainAPI struct {
	keyCallbacks, valueCallbacks uintptr
	lookup                       func(uintptr, uintptr) uintptr
	copyKey                      func(uintptr, int64, uintptr) uintptr
	dict                         func(uintptr, int64, uintptr, uintptr) uintptr
	put                          func(uintptr, uintptr, uintptr)
	remove                       func(uintptr, uintptr)
	stringNew                    func(uintptr, string, uint32) uintptr
	dataNew                      func(uintptr, *byte, int64) uintptr
	dataLen                      func(uintptr) int64
	dataBytes                    func(uintptr) unsafe.Pointer
	release                      func(uintptr)
	add                          func(uintptr, *uintptr) int32
	update                       func(uintptr, uintptr) int32
	get                          func(uintptr, *uintptr) int32
	delete                       func(uintptr) int32
	keys                         map[string]uintptr
}

var nativeKeychain struct {
	once sync.Once
	api  keychainAPI
	err  error
}

func nativeAPI() (*keychainAPI, error) {
	nativeKeychain.once.Do(func() {
		sec, e := purego.Dlopen("/System/Library/Frameworks/Security.framework/Security", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if e != nil {
			nativeKeychain.err = fmt.Errorf("cannot load macOS Security framework")
			return
		}
		cf, e := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if e != nil {
			nativeKeychain.err = fmt.Errorf("cannot load macOS CoreFoundation framework")
			return
		}
		libc, e := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if e != nil {
			nativeKeychain.err = e
			return
		}
		var readPointer func(*uintptr, uintptr, uintptr) uintptr
		purego.RegisterLibFunc(&readPointer, libc, "memcpy")
		a := &nativeKeychain.api
		var callbackErr error
		a.keyCallbacks, callbackErr = purego.Dlsym(cf, "kCFTypeDictionaryKeyCallBacks")
		if callbackErr != nil {
			nativeKeychain.err = callbackErr
			return
		}
		a.valueCallbacks, callbackErr = purego.Dlsym(cf, "kCFTypeDictionaryValueCallBacks")
		if callbackErr != nil {
			nativeKeychain.err = callbackErr
			return
		}
		purego.RegisterLibFunc(&a.lookup, cf, "CFDictionaryGetValue")
		purego.RegisterLibFunc(&a.copyKey, cf, "CFStringCreateMutableCopy")
		a.keys = map[string]uintptr{}
		for _, name := range []string{"kSecClass", "kSecClassGenericPassword", "kSecAttrService", "kSecAttrAccount", "kSecValueData", "kSecReturnData"} {
			address, e := purego.Dlsym(sec, name)
			if e != nil {
				nativeKeychain.err = fmt.Errorf("missing macOS Keychain symbol %s", name)
				return
			}
			var value uintptr
			readPointer(&value, address, unsafe.Sizeof(value))
			a.keys[name] = value
		}
		address, e := purego.Dlsym(cf, "kCFBooleanTrue")
		if e != nil {
			nativeKeychain.err = e
			return
		}
		var value uintptr
		readPointer(&value, address, unsafe.Sizeof(value))
		a.keys["true"] = value
		purego.RegisterLibFunc(&a.dict, cf, "CFDictionaryCreateMutable")
		purego.RegisterLibFunc(&a.put, cf, "CFDictionarySetValue")
		purego.RegisterLibFunc(&a.remove, cf, "CFDictionaryRemoveValue")
		purego.RegisterLibFunc(&a.stringNew, cf, "CFStringCreateWithCString")
		purego.RegisterLibFunc(&a.dataNew, cf, "CFDataCreate")
		purego.RegisterLibFunc(&a.dataLen, cf, "CFDataGetLength")
		purego.RegisterLibFunc(&a.dataBytes, cf, "CFDataGetBytePtr")
		purego.RegisterLibFunc(&a.release, cf, "CFRelease")
		purego.RegisterLibFunc(&a.add, sec, "SecItemAdd")
		purego.RegisterLibFunc(&a.update, sec, "SecItemUpdate")
		purego.RegisterLibFunc(&a.get, sec, "SecItemCopyMatching")
		purego.RegisterLibFunc(&a.delete, sec, "SecItemDelete")
	})
	if nativeKeychain.err != nil {
		return nil, nativeKeychain.err
	}
	return &nativeKeychain.api, nil
}
func (a *keychainAPI) query(key string) (uintptr, func(), error) {
	if strings.ContainsRune(key, 0) {
		return 0, func() {}, fmt.Errorf("invalid credential key")
	}
	serviceName := a.stringNew(0, service, 0x08000100)
	account := a.stringNew(0, key, 0x08000100)
	q := a.dict(0, 0, a.keyCallbacks, a.valueCallbacks)
	if serviceName == 0 || account == 0 || q == 0 {
		if serviceName != 0 {
			a.release(serviceName)
		}
		if account != 0 {
			a.release(account)
		}
		if q != 0 {
			a.release(q)
		}
		return 0, func() {}, fmt.Errorf("cannot allocate macOS Keychain query")
	}
	a.put(q, a.keys["kSecClass"], a.keys["kSecClassGenericPassword"])
	a.put(q, a.keys["kSecAttrService"], serviceName)
	a.put(q, a.keys["kSecAttrAccount"], account)
	return q, func() { a.release(q); a.release(serviceName); a.release(account) }, nil
}
func keychainError(code int32) error {
	switch code {
	case 0:
		return nil
	case -25300:
		return ErrNotFound
	case -128:
		return fmt.Errorf("macOS Keychain access was cancelled")
	case -25293, -25308:
		return fmt.Errorf("macOS Keychain is locked or access was denied (%d); unlock it and authorize Irkki", code)
	default:
		return fmt.Errorf("macOS Keychain error %d", code)
	}
}
func platformGet(key string) (string, error) {
	a, e := nativeAPI()
	if e != nil {
		return "", e
	}
	q, free, e := a.query(key)
	if e != nil {
		return "", e
	}
	defer free()
	a.put(q, a.keys["kSecReturnData"], a.keys["true"])
	var result uintptr
	code := a.get(q, &result)
	if e = keychainError(code); e != nil {
		return "", e
	}
	if result == 0 {
		return "", fmt.Errorf("macOS Keychain returned no secret data")
	}
	defer a.release(result)
	length := a.dataLen(result)
	if length < 0 || length > 1<<20 {
		return "", fmt.Errorf("invalid Keychain data length")
	}
	if length == 0 {
		return "", nil
	}
	data := append([]byte(nil), unsafe.Slice((*byte)(a.dataBytes(result)), int(length))...)
	value := string(data)
	// Preserve access to items previously saved by go-keyring's CLI provider.
	if strings.HasPrefix(value, "go-keyring-base64:") {
		raw, e := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, "go-keyring-base64:"))
		if e != nil {
			return "", fmt.Errorf("invalid legacy Keychain data")
		}
		return string(raw), nil
	}
	if strings.HasPrefix(value, "go-keyring-encoded:") {
		raw, e := hex.DecodeString(strings.TrimPrefix(value, "go-keyring-encoded:"))
		if e != nil {
			return "", fmt.Errorf("invalid legacy Keychain data")
		}
		return string(raw), nil
	}
	return value, nil
}
func platformSet(key, value string) error {
	a, e := nativeAPI()
	if e != nil {
		return e
	}
	q, free, e := a.query(key)
	if e != nil {
		return e
	}
	defer free()
	encoded := []byte("go-keyring-base64:" + base64.StdEncoding.EncodeToString([]byte(value)))
	if len(encoded) > 1<<20 {
		return fmt.Errorf("credential exceeds 1 MiB")
	}
	data := a.dataNew(0, &encoded[0], int64(len(encoded)))
	if data == 0 {
		return fmt.Errorf("cannot allocate Keychain secret")
	}
	defer a.release(data)
	a.put(q, a.keys["kSecValueData"], data)
	code := a.add(q, nil)
	if code == -25299 {
		a.remove(q, a.keys["kSecValueData"])
		attrs := a.dict(0, 0, a.keyCallbacks, a.valueCallbacks)
		defer a.release(attrs)
		a.put(attrs, a.keys["kSecValueData"], data)
		code = a.update(q, attrs)
	}
	return keychainError(code)
}
func platformDelete(key string) error {
	a, e := nativeAPI()
	if e != nil {
		return e
	}
	q, free, e := a.query(key)
	if e != nil {
		return e
	}
	defer free()
	return keychainError(a.delete(q))
}
