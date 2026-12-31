// Package store keeps everything on the device, encrypted with AES-256-GCM. File names give nothing away either.
package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

type Store struct {
	dir  string
	key  []byte
	aead cipher.AEAD
	mu   sync.Mutex
}

var ErrNone = errors.New("nothing saved under that name")

func Open(dir string, key []byte) (*Store, error) {
	if len(key) != 32 {
		return nil, errors.New("the storage key should be 32 bytes")
	}
	sub := func(use string) []byte { m := hmac.New(sha256.New, key); m.Write([]byte(use)); return m.Sum(nil) }
	b, err := aes.NewCipher(sub("thistle-mail data"))
	if err != nil {
		return nil, err
	}
	a, err := cipher.NewGCM(b)
	if err != nil {
		return nil, err
	}
	for _, d := range []string{"", "data", "mail"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o700); err != nil {
			return nil, err
		}
	}
	return &Store{dir: dir, key: sub("thistle-mail names"), aead: a}, nil
}

// Mail (names starting "mail/") can be thrown away and fetched again. The rest can't.
func (s *Store) path(name string) string {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte(name))
	d := "data"
	if strings.HasPrefix(name, "mail/") {
		d = "mail"
	}
	return filepath.Join(s.dir, d, hex.EncodeToString(m.Sum(nil)[:20]))
}

func (s *Store) Write(name string, b []byte) error {
	n := make([]byte, s.aead.NonceSize(), s.aead.NonceSize()+len(b)+16)
	rand.Read(n)
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.path(name)
	f, err := os.OpenFile(p+".new", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(s.aead.Seal(n, n, b, []byte(name)))
	if err == nil && !strings.HasPrefix(name, "mail/") {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(p + ".new")
		return err
	}
	return os.Rename(p+".new", p)
}

func (s *Store) Read(name string) ([]byte, error) {
	b, err := os.ReadFile(s.path(name))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNone
	}
	if err != nil {
		return nil, err
	}
	n := s.aead.NonceSize()
	if len(b) < n {
		return nil, errors.New("a saved file is damaged")
	}
	o, err := s.aead.Open(nil, b[:n], b[n:], []byte(name))
	if err != nil {
		return nil, errors.New("a saved file can't be unlocked: it's damaged, or the key has changed")
	}
	return o, nil
}

// Has says whether something is kept under that name.
func (s *Store) Has(name string) bool { _, err := os.Stat(s.path(name)); return err == nil }

func (s *Store) Put(name string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.Write(name, b)
}

func (s *Store) Get(name string, v any) error {
	b, err := s.Read(name)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func (s *Store) Remove(name string) { os.Remove(s.path(name)) }

// Trim keeps the saved mail under limit bytes, dropping what was saved longest ago.
func (s *Store) Trim(limit int64) {
	type file struct {
		path string
		size int64
		at   int64
	}
	var all []file
	var sum int64
	es, _ := os.ReadDir(filepath.Join(s.dir, "mail"))
	for _, e := range es {
		if i, err := e.Info(); err == nil {
			all = append(all, file{filepath.Join(s.dir, "mail", e.Name()), i.Size(), i.ModTime().UnixNano()})
			sum += i.Size()
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].at < all[j].at })
	for _, f := range all {
		if sum <= limit {
			return
		}
		if os.Remove(f.path) == nil {
			sum -= f.size
		}
	}
}

// ForgetMail empties the saved mail.
func (s *Store) ForgetMail() { s.Trim(0) }
