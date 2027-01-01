// The mail reader and writer on their own, for the comparison with Python's. See make.py and back.py.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	"github.com/Edx-X11/Thistle-Mail/internal/mime"
)

func main() {
	dir := os.Args[1]
	if os.Args[2] == "write" { // drafts come in, messages and what the reader makes of them go in the folder
		d := json.NewDecoder(os.Stdin)
		for i := 0; d.More(); i++ {
			var x mime.Draft
			if err := d.Decode(&x); err != nil {
				panic(err)
			}
			b, err := x.Write(false)
			if err != nil {
				continue
			}
			r, _ := json.Marshal(mime.Read(b))
			os.WriteFile(fmt.Sprintf("%s/%d.eml", dir, i), b, 0o600)
			os.WriteFile(fmt.Sprintf("%s/%d.json", dir, i), r, 0o600)
		}
		return
	}
	n, _ := strconv.Atoi(os.Args[2])
	e := json.NewEncoder(os.Stdout)
	for i := 0; i < n; i++ {
		b, _ := os.ReadFile(fmt.Sprintf("%s/%d.eml", dir, i))
		m := mime.Read(b)
		var d []byte
		if len(m.Parts) == 1 {
			d = m.Parts[0].Data()
		}
		e.Encode(map[string]any{"m": m, "data": d})
	}
}
