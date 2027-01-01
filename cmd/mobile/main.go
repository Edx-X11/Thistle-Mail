// The mail engine as a library for the phone apps. iOS links it (c-archive); Android loads it (c-shared).
package main

/*
#include <stdlib.h>
*/
import "C"

import (
	"encoding/base64"
	"encoding/json"
	"sync"
	"unsafe"

	"github.com/Edx-X11/Thistle-Mail/internal/engine"
	"github.com/Edx-X11/Thistle-Mail/internal/store"
	"github.com/Edx-X11/Thistle-Mail/internal/update"
	"github.com/Edx-X11/Thistle-Mail/internal/web"
)

var (
	version = "dev"
	mu      sync.Mutex
	s       *web.Server
)

func answer(v any) string { b, _ := json.Marshal(v); return string(b) }

// start opens everything once, and gives {"url":...} or {"error":...}.
func start(dir, key, platform string) string {
	mu.Lock()
	defer mu.Unlock()
	if s != nil {
		return answer(map[string]string{"url": s.URL()})
	}
	fail := func(err error) string { return answer(map[string]string{"error": err.Error()}) }
	k, err := base64.StdEncoding.DecodeString(key)
	if err != nil {
		return fail(err)
	}
	st, err := store.Open(dir, k)
	if err != nil {
		return fail(err)
	}
	e, err := engine.New(st)
	if err != nil {
		return fail(err)
	}
	where := map[string]string{"android": "Android Keystore", "ios": "Keychain"}[platform]
	n := web.New(e, web.Info{Version: version, Platform: platform, Key: where})
	n.Up = update.New(version, dir, platform)
	if err := n.Start("127.0.0.1:0"); err != nil {
		return fail(err)
	}
	e.Start()
	s = n
	return answer(map[string]string{"url": s.URL()})
}

func wake() string {
	mu.Lock()
	defer mu.Unlock()
	if s == nil {
		return "{}"
	}
	return answer(map[string]string{"url": s.Wake()})
}

// check looks for new mail once and gives a list of what arrived.
func check() string {
	mu.Lock()
	x := s
	mu.Unlock()
	if x == nil {
		return "[]"
	}
	return answer(x.E.Check())
}

func mailto(u string) {
	mu.Lock()
	defer mu.Unlock()
	if s != nil {
		s.Mailto(u)
	}
}

//export TMStart
func TMStart(dir, key, platform *C.char) *C.char {
	return C.CString(start(C.GoString(dir), C.GoString(key), C.GoString(platform)))
}

//export TMWake
func TMWake() *C.char { return C.CString(wake()) }

//export TMCheck
func TMCheck() *C.char { return C.CString(check()) }

//export TMMailto
func TMMailto(u *C.char) { mailto(C.GoString(u)) }

//export TMFree
func TMFree(p *C.char) { C.free(unsafe.Pointer(p)) }

func main() {}
