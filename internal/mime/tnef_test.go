package mime

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

func packed(name string, data []byte) []byte {
	var b bytes.Buffer
	le := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	put := func(level byte, id uint32, v []byte) {
		b.WriteByte(level)
		le(id)
		le(uint32(len(v)))
		b.Write(v)
		var sum uint16
		for _, c := range v {
			sum += uint16(c)
		}
		le(sum)
	}
	le(uint32(0x223e9f78))
	le(uint16(1))
	put(1, 0x00089006, []byte{0, 0, 1, 0})
	put(2, 0x00069002, make([]byte, 14))
	put(2, 0x00018010, []byte("SHORT~1.TXT\x00"))
	put(2, 0x0006800f, data)
	var m bytes.Buffer
	w := func(v any) { binary.Write(&m, binary.LittleEndian, v) }
	w(uint32(3))
	w(uint32(0x0e210003)) // a number first
	w(uint32(7))
	w(uint32(0x8001000b)) // then something with a name of its own
	m.Write(make([]byte, 16))
	w(uint32(1))
	w(uint32(6))
	m.Write([]byte{'a', 0, 'b', 0, 0, 0, 0, 0})
	w(uint32(1))
	w(uint32(0x3707001f))
	u := utf16.Encode([]rune(name + "\x00"))
	w(uint32(1))
	w(uint32(2 * len(u)))
	w(u)
	m.Write(make([]byte, (4-2*len(u)%4)%4))
	put(2, 0x00069005, m.Bytes())
	return b.Bytes()
}

func TestWinmail(t *testing.T) {
	d := packed("Über uns.txt", []byte("hello"))
	m := Read([]byte("Subject: x\nContent-Type: multipart/mixed; boundary=b\n\n--b\n\nText\n--b\nContent-Type: application/ms-tnef; name=winmail.dat\nContent-Transfer-Encoding: base64\n\n" + base64.StdEncoding.EncodeToString(d) + "\n--b--\n"))
	if len(m.Parts) != 1 || m.Parts[0].Name != "Über uns.txt" || string(m.Parts[0].Data()) != "hello" || m.Parts[0].Index != 0 {
		t.Fatalf("%+v", m.Parts)
	}
	if m = Read([]byte("Content-Type: application/ms-tnef; name=winmail.dat\n\nnonsense")); len(m.Parts) != 1 || m.Parts[0].Name != "winmail.dat" {
		t.Fatalf("%+v", m.Parts)
	}
}

func FuzzWinmail(f *testing.F) {
	f.Add(packed("a.txt", []byte("x")))
	f.Fuzz(func(t *testing.T, b []byte) { tnef(b) })
}
