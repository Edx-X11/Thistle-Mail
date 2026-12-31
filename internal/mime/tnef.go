package mime

import (
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

// Outlook sometimes sends its files packed in a winmail.dat (TNEF). This takes them out again.

func tnef(b []byte) []Part {
	if len(b) < 6 || binary.LittleEndian.Uint32(b) != 0x223e9f78 {
		return nil
	}
	var out []Part
	var cur *Part
	done := func() {
		if cur != nil && len(cur.data) > 0 && len(out) < 100 {
			if cur.Name = fileName(cur.Name); cur.Name == "" {
				cur.Name = "attachment"
			}
			cur.Size = len(cur.data)
			out = append(out, *cur)
		}
		cur = nil
	}
	for b = b[6:]; len(b) >= 11; {
		id, n := binary.LittleEndian.Uint32(b[1:]), int(binary.LittleEndian.Uint32(b[5:]))
		if n < 0 || n > len(b)-11 {
			break
		}
		v := b[9 : 9+n]
		b = b[11+n:]
		switch id & 0xffff {
		case 0x9002: // a new attachment
			done()
			cur = &Part{Type: "application/octet-stream"}
		case 0x8010: // its short name
			if cur != nil && cur.Name == "" {
				cur.Name, _ = Decode("windows-1252", []byte(strings.TrimRight(string(v), "\x00")))
			}
		case 0x800f: // its contents
			if cur != nil {
				cur.data = v
			}
		case 0x9005: // more about it, where the long name is
			if cur != nil {
				if name := longName(v); name != "" {
					cur.Name = name
				}
			}
		}
	}
	done()
	return out
}

// longName looks through MAPI properties for the attachment's full file name.
func longName(b []byte) string {
	if len(b) < 4 {
		return ""
	}
	count := binary.LittleEndian.Uint32(b)
	b = b[4:]
	take := func(n int) []byte {
		if n < 0 || n > len(b) {
			b = nil
			return nil
		}
		v := b[:n]
		b = b[n:]
		return v
	}
	num := func() int {
		if v := take(4); v != nil {
			return int(binary.LittleEndian.Uint32(v))
		}
		return -1
	}
	for ; count > 0 && len(b) >= 4; count-- {
		h := take(4)
		kind, id := binary.LittleEndian.Uint16(h), binary.LittleEndian.Uint16(h[2:])
		if id >= 0x8000 { // a property with a name of its own
			take(16)
			switch num() {
			case 0:
				take(4)
			case 1:
				n := num()
				take((n + 3) &^ 3)
			default:
				return ""
			}
		}
		times := 1
		if kind&0x1000 != 0 || kind == 0x1e || kind == 0x1f || kind == 0x102 || kind == 0xd {
			if times = num(); times < 0 || times > 1000 {
				return ""
			}
		}
		for ; times > 0; times-- {
			switch kind &^ 0x1000 {
			case 2, 0xb: // two bytes, padded to four
				take(4)
			case 3, 4, 0xa:
				take(4)
			case 5, 6, 7, 0x14, 0x40:
				take(8)
			case 0x48:
				take(16)
			case 0x1e, 0x1f, 0x102, 0xd:
				n := num()
				v := take(n)
				take((4 - n%4) % 4)
				if id != 0x3707 || v == nil {
					continue
				}
				if kind == 0x1f {
					u := make([]uint16, len(v)/2)
					for i := range u {
						u[i] = binary.LittleEndian.Uint16(v[2*i:])
					}
					return strings.TrimRight(string(utf16.Decode(u)), "\x00")
				}
				s, _ := Decode("windows-1252", []byte(strings.TrimRight(string(v), "\x00")))
				return s
			default:
				return ""
			}
		}
	}
	return ""
}
