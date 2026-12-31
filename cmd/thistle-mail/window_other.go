//go:build !linux || !cgo

package main

// Without a window of its own, the app opens in a browser. The Mac and Windows apps have theirs around this program.
func canWindow() bool               { return false }
func window(u string, _ bool) error { return inBrowser(u) }
func show()                         {}
func quit()                         {}
