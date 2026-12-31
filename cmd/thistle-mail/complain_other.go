//go:build !windows && !(linux && cgo)

package main

import (
	"fmt"
	"os"
)

func complain(err error) { fmt.Fprintln(os.Stderr, "Thistle Mail: "+err.Error()) }
