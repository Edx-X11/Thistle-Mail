package main

import (
	"encoding/json"
	"fmt"
	"github.com/Edx-X11/Thistle-Mail/internal/mime"
	"os"
)

func main() {
	var n int
	fmt.Sscan(os.Args[2], &n)
	e := json.NewEncoder(os.Stdout)
	for i := 0; i < n; i++ {
		b, _ := os.ReadFile(fmt.Sprintf("%s/%d.eml", os.Args[1], i))
		m := mime.Read(b)
		var d []byte
		if len(m.Parts) == 1 {
			d = m.Parts[0].Data()
		}
		e.Encode(map[string]any{"m": m, "data": d})
	}
}
