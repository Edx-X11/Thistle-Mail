//go:build !windows

package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, x := range []struct {
		a, b string
		want bool
	}{{"0.2.0", "0.1.0", true}, {"v0.1.10", "0.1.9", true}, {"0.1.0", "0.1.0", false}, {"0.1.0", "0.2.0", false}, {"1.0.0", "dev", false}, {"9.0.0-rc1", "0.1.0", false}, {"1.0.0", "0.1.0-legacy", false}, {"../9.0.0", "0.1.0", false}} {
		if got := Newer(x.a, x.b); got != x.want {
			t.Errorf("%s over %s: %v", x.a, x.b, got)
		}
	}
}

func program(v string) []byte { return []byte("#!/bin/sh\necho Thistle Mail " + v + "\n") }

func packed(b []byte) []byte {
	var out bytes.Buffer
	z := gzip.NewWriter(&out)
	w := tar.NewWriter(z)
	w.WriteHeader(&tar.Header{Name: "thistle-mail-x/thistle-mail.1", Mode: 0o644, Size: 3})
	w.Write([]byte("man"))
	w.WriteHeader(&tar.Header{Name: "thistle-mail-x/thistle-mail", Mode: 0o755, Size: int64(len(b))})
	w.Write(b)
	w.Close()
	z.Close()
	return out.Bytes()
}

func TestUpdating(t *testing.T) {
	latest, file, sums, asked := "0.2.0", packed(program("0.2.0")), "", 0
	good := func() string { return fmt.Sprintf("%x  thistle-mail-0.2.0-test.tar.gz\n", sha256.Sum256(file)) }
	sums = good()
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			if latest == "" {
				http.NotFound(w, r)
				return
			}
			fmt.Fprintf(w, `{"tag_name":"v%s"}`, latest)
		case "/download/v0.2.0/SHA256SUMS":
			fmt.Fprint(w, sums)
		case "/download/v0.2.0/thistle-mail-0.2.0-test.tar.gz":
			asked++
			w.Write(file)
		default:
			http.NotFound(w, r)
		}
	}))
	defer web.Close()
	Test = web.URL
	defer func() { Test = "" }()
	ctx := context.Background()
	dir := t.TempDir()
	target := filepath.Join(dir, "thistle-mail")
	fresh := func() *Updater {
		u := New("0.1.0", dir, "")
		u.how, u.target, u.asset = swap, target, func(v string) string { return "thistle-mail-" + v + "-test.tar.gz" }
		return u
	}
	now := func() string { b, _ := os.ReadFile(target); return string(b) }
	os.WriteFile(target, program("0.1.0"), 0o755)

	u := fresh()
	sums = strings.Repeat("0", 64) + "  thistle-mail-0.2.0-test.tar.gz\n"
	if _, err := u.Get(ctx, "0.2.0"); err == nil || now() != string(program("0.1.0")) {
		t.Fatal("took a download that isn't what it should be", err)
	}
	sums = "nothing\n"
	if _, err := u.Get(ctx, "0.2.0"); err == nil {
		t.Fatal("took a download nobody vouched for")
	}
	for _, v := range []string{"0.1.0", "0.0.9", "../../0.2.0", ""} {
		if s, err := u.Get(ctx, v); err != nil || s.New != "" || s.Ready {
			t.Fatal("went to ", v, s, err)
		}
	}
	// one that doesn't start here leaves the old one alone, and isn't tried again
	file = packed([]byte("#!/bin/sh\nexit 1\n"))
	sums = good()
	if _, err := u.Get(ctx, "0.2.0"); err == nil || now() != string(program("0.1.0")) {
		t.Fatal("put in a program that doesn't run", err)
	}
	if s, err := fresh().Look(ctx); err != nil || s.New != "0.2.0" || s.How != byHand {
		t.Fatal(s, err)
	}
	os.RemoveAll(filepath.Join(dir, "update"))

	file = packed(program("0.2.0"))
	sums = good()
	u = fresh()
	s, err := u.Look(ctx)
	if err != nil || s.New != "0.2.0" || s.Ready || s.How != swap {
		t.Fatal(s, err)
	}
	asked = 0
	if s, err = u.Get(ctx, s.New); err != nil || !s.Ready || now() != string(program("0.2.0")) {
		t.Fatal(s, err, now())
	}
	if s, err = u.Get(ctx, s.New); err != nil || !s.Ready || asked != 1 {
		t.Fatal("fetched it twice", s, err, asked)
	}
	if i, _ := os.Stat(target); i.Mode().Perm() != 0o755 {
		t.Fatal(i.Mode())
	}
	if l, _ := filepath.Glob(filepath.Join(dir, ".*")); len(l) != 0 {
		t.Fatal("left things behind", l)
	}
	latest = ""
	if s, err = u.Look(ctx); err != nil || s.New != "" {
		t.Fatal("no release yet isn't a mistake", s, err)
	}
	for _, v := range []string{"dev", "0.1.0-legacy"} {
		if u := New(v, dir, "android"); u.how != byHand {
			t.Fatal(v, "would update itself")
		}
	}
}
