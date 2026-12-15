package library

import (
	"bytes"
	"encoding/binary"
)

// Helpers that build small tagged files for tests.

func syncsafeBytes(n int) []byte {
	return []byte{byte(n >> 21 & 0x7f), byte(n >> 14 & 0x7f), byte(n >> 7 & 0x7f), byte(n & 0x7f)}
}

// FakeJPEG is a picture big enough to count as album art.
var FakeJPEG = append([]byte{0xff, 0xd8, 0xff, 0xe0}, bytes.Repeat([]byte{0x42}, 200)...)

func id3Frame(ver byte, id string, flags uint16, body []byte) []byte {
	var b bytes.Buffer
	b.WriteString(id)
	if ver == 4 {
		b.Write(syncsafeBytes(len(body)))
	} else {
		binary.Write(&b, binary.BigEndian, uint32(len(body)))
	}
	binary.Write(&b, binary.BigEndian, flags)
	b.Write(body)
	return b.Bytes()
}

// BuildID3 returns an ID3v2.3 or v2.4 tag followed by fake MP3 frames.
func BuildID3(ver byte, title, artist string, art []byte) []byte {
	var frames bytes.Buffer
	if ver == 4 {
		frames.Write(id3Frame(4, "TIT2", 0, append([]byte{3}, title...)))
	} else {
		// UTF-16 with BOM
		u := []byte{1, 0xff, 0xfe}
		for _, r := range title {
			u = append(u, byte(r), byte(r>>8))
		}
		frames.Write(id3Frame(3, "TIT2", 0, append(u, 0, 0)))
	}
	frames.Write(id3Frame(ver, "TPE1", 0, append([]byte{0}, artist...)))
	if art != nil {
		body := []byte{0}
		body = append(body, "image/jpeg"...)
		body = append(body, 0, 3) // terminator, front cover
		body = append(body, "cover"...)
		body = append(body, 0)
		body = append(body, art...)
		frames.Write(id3Frame(ver, "APIC", 0, body))
	}
	frames.Write(make([]byte, 32)) // padding
	var out bytes.Buffer
	out.WriteString("ID3")
	out.Write([]byte{ver, 0, 0})
	out.Write(syncsafeBytes(frames.Len()))
	out.Write(frames.Bytes())
	out.Write([]byte{0xff, 0xfb, 0x90, 0x00})
	out.Write(make([]byte, 400))
	return out.Bytes()
}

// BuildFLAC returns a FLAC header with a Vorbis comment and a picture.
func BuildFLAC(title, artist string, art []byte) []byte {
	le := binary.LittleEndian
	var vc bytes.Buffer
	vendor := "test"
	binary.Write(&vc, le, uint32(len(vendor)))
	vc.WriteString(vendor)
	comments := []string{"TITLE=" + title, "ARTIST=" + artist, "ALBUM=x"}
	binary.Write(&vc, le, uint32(len(comments)))
	for _, c := range comments {
		binary.Write(&vc, le, uint32(len(c)))
		vc.WriteString(c)
	}
	var pic bytes.Buffer
	be := binary.BigEndian
	binary.Write(&pic, be, uint32(3))
	binary.Write(&pic, be, uint32(len("image/jpeg")))
	pic.WriteString("image/jpeg")
	binary.Write(&pic, be, uint32(0))
	pic.Write(make([]byte, 16))
	binary.Write(&pic, be, uint32(len(art)))
	pic.Write(art)

	block := func(typ byte, last bool, body []byte) []byte {
		h := []byte{typ, byte(len(body) >> 16), byte(len(body) >> 8), byte(len(body))}
		if last {
			h[0] |= 0x80
		}
		return append(h, body...)
	}
	var out bytes.Buffer
	out.WriteString("fLaC")
	out.Write(block(0, false, make([]byte, 34))) // STREAMINFO
	out.Write(block(4, false, vc.Bytes()))
	out.Write(block(6, true, pic.Bytes()))
	out.Write(make([]byte, 100))
	return out.Bytes()
}
