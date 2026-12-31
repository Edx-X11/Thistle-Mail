// Package old has the few newer parts of Go this app uses, so it also compiles with Go 1.20. That's the last version
// whose programs run on Windows 7 and macOS 10.13. Thistle Mail Legacy is built with it.
package old

import "context"

type number interface {
	~int | ~int64 | ~uint32
}

func Min[T number](a, b T) T {
	if a < b {
		return a
	}
	return b
}

func Max[T number](a, b T) T {
	if a > b {
		return a
	}
	return b
}

func Contains[T comparable](l []T, x T) bool {
	for _, y := range l {
		if x == y {
			return true
		}
	}
	return false
}

// After runs f when ctx ends, unless stop is called first.
func After(ctx context.Context, f func()) (stop func()) {
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			f()
		case <-done:
		}
	}()
	return func() { close(done) }
}
