package library

import (
	"bytes"
	"encoding/binary"
	"io"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Meta is what we read from a song's embedded tags.
type Meta struct {
	Title  string
	Artist string
	Art    *ArtRef // embedded picture, nil when there is none
}

// ArtRef points at the raw bytes of an embedded picture inside the audio file,
// so the server can send it without keeping images in memory.
type ArtRef struct {
	Offset int64
	Length int64
	Mime   string
}

const (
	maxTextFrame  = 64 << 10 // largest text frame or comment block we read
	minArtBytes   = 64       // smaller "pictures" are placeholders
	picHeaderPeek = 4 << 10  // enough to read a picture's mime type and description
	coverFront    = 3        // ID3 / FLAC picture type for the front cover
)

// ReadMeta reads title, artist and album art from ID3v2 (MP3, and ID3 in
// front of other formats) or FLAC (Vorbis comments + PICTURE). Files it does
// not understand return an empty Meta.
func ReadMeta(r io.ReaderAt, size int64) Meta {
	head := make([]byte, 10)
	if n, _ := r.ReadAt(head, 0); n < 10 {
		return Meta{}
	}
	switch {
	case bytes.HasPrefix(head, []byte("ID3")):
		return readID3(r, size, head)
	case bytes.HasPrefix(head, []byte("fLaC")):
		return readFLAC(r, size)
	}
	return Meta{}
}

func syncsafe(b []byte) int64 {
	return int64(b[0]&0x7f)<<21 | int64(b[1]&0x7f)<<14 | int64(b[2]&0x7f)<<7 | int64(b[3]&0x7f)
}

func be24(b []byte) int64 { return int64(b[0])<<16 | int64(b[1])<<8 | int64(b[2]) }

func readAt(r io.ReaderAt, off, n int64) []byte {
	if n <= 0 {
		return nil
	}
	b := make([]byte, n)
	got, _ := r.ReadAt(b, off)
	return b[:got]
}

// removeUnsync undoes ID3 "unsynchronisation" (every FF 00 becomes FF).
func removeUnsync(b []byte) []byte {
	return bytes.ReplaceAll(b, []byte{0xff, 0x00}, []byte{0xff})
}

func readID3(r io.ReaderAt, size int64, head []byte) Meta {
	var out Meta
	ver, flags := head[3], head[5]
	if ver < 2 || ver > 4 {
		return out
	}
	tagEnd := 10 + syncsafe(head[6:10])
	if tagEnd > size {
		tagEnd = size
	}
	tagUnsync := flags&0x80 != 0

	p := int64(10)
	if flags&0x40 != 0 && ver >= 3 { // extended header
		b := readAt(r, p, 4)
		if len(b) < 4 {
			return out
		}
		if ver == 4 {
			p += syncsafe(b)
		} else {
			p += int64(binary.BigEndian.Uint32(b)) + 4
		}
	}

	idLen, hdrLen := int64(4), int64(10)
	if ver == 2 {
		idLen, hdrLen = 3, 6
	}
	bestArtType := -1
	for p+hdrLen <= tagEnd {
		hdr := readAt(r, p, hdrLen)
		if int64(len(hdr)) < hdrLen {
			break
		}
		id := string(hdr[:idLen])
		if !isFrameID(id) {
			break // padding or garbage
		}
		var fsz int64
		switch ver {
		case 2:
			fsz = be24(hdr[3:6])
		case 3:
			fsz = int64(binary.BigEndian.Uint32(hdr[4:8]))
		default:
			fsz = syncsafe(hdr[4:8])
		}
		start, end := p+hdrLen, p+hdrLen+fsz
		if fsz <= 0 || end > tagEnd {
			break
		}
		p = end

		// Frame format flags: skip frames we can't read in place.
		unsync := tagUnsync
		if ver >= 3 {
			ff := hdr[9]
			if ver == 3 {
				if ff&0xc0 != 0 { // compressed or encrypted
					continue
				}
				if ff&0x20 != 0 { // grouping id
					start++
				}
			} else {
				if ff&0x0c != 0 { // compressed or encrypted
					continue
				}
				if ff&0x40 != 0 { // grouping id
					start++
				}
				if ff&0x01 != 0 { // data length indicator
					start += 4
				}
				unsync = unsync || ff&0x02 != 0
			}
			if start >= end {
				continue
			}
		}

		switch id {
		case "TIT2", "TT2", "TPE1", "TP1":
			n := end - start
			if n > maxTextFrame {
				n = maxTextFrame
			}
			d := readAt(r, start, n)
			if unsync {
				d = removeUnsync(d)
			}
			if len(d) < 2 {
				continue
			}
			s := decodeID3Text(d[1:], d[0])
			if (id == "TIT2" || id == "TT2") && out.Title == "" {
				out.Title = s
			}
			if (id == "TPE1" || id == "TP1") && out.Artist == "" {
				out.Artist = s
			}
		case "APIC", "PIC":
			if unsync || bestArtType == coverFront {
				continue // unsynchronised art can't be served straight from the file
			}
			if art, ptype := parseID3Picture(r, id, start, end); art != nil && (out.Art == nil || ptype == coverFront) {
				out.Art, bestArtType = art, ptype
			}
		}
	}
	return out
}

func isFrameID(id string) bool {
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !(c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return id != ""
}

// parseID3Picture finds where the image bytes start inside an APIC/PIC frame.
func parseID3Picture(r io.ReaderAt, id string, start, end int64) (*ArtRef, int) {
	peek := end - start
	if peek > picHeaderPeek {
		peek = picHeaderPeek
	}
	d := readAt(r, start, peek)
	if len(d) < 6 {
		return nil, -1
	}
	enc := d[0]
	var mime string
	q := 1
	if id == "PIC" {
		mime = "image/" + strings.ToLower(string(d[1:4]))
		q = 4
	} else {
		t := bytes.IndexByte(d[1:], 0)
		if t < 0 {
			return nil, -1
		}
		mime = strings.ToLower(latin1(d[1 : 1+t]))
		q = 1 + t + 1
	}
	if q >= len(d) {
		return nil, -1
	}
	ptype := int(d[q])
	q++
	term := findTerm(d, q, enc)
	if term < 0 {
		return nil, -1
	}
	if enc == 1 || enc == 2 {
		q = term + 2
	} else {
		q = term + 1
	}
	imgStart := start + int64(q)
	imgLen := end - imgStart
	if imgLen <= minArtBytes {
		return nil, -1
	}
	return &ArtRef{Offset: imgStart, Length: imgLen, Mime: fixMime(mime, readAt(r, imgStart, 4))}, ptype
}

// findTerm finds the end of a null-terminated string in the given ID3 text encoding.
func findTerm(b []byte, start int, enc byte) int {
	if enc == 1 || enc == 2 {
		for i := start; i+1 < len(b); i += 2 {
			if b[i] == 0 && b[i+1] == 0 {
				return i
			}
		}
		return -1
	}
	for i := start; i < len(b); i++ {
		if b[i] == 0 {
			return i
		}
	}
	return -1
}

func latin1(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

func decodeUTF16(b []byte, bigEndian bool) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		if bigEndian {
			u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
		} else {
			u = append(u, uint16(b[i+1])<<8|uint16(b[i]))
		}
	}
	return string(utf16.Decode(u))
}

// decodeID3Text decodes a text frame body and returns its first value.
func decodeID3Text(b []byte, enc byte) string {
	var s string
	switch enc {
	case 0:
		s = latin1(b)
	case 1: // UTF-16 with byte order mark
		switch {
		case len(b) >= 2 && b[0] == 0xfe && b[1] == 0xff:
			s = decodeUTF16(b[2:], true)
		case len(b) >= 2 && b[0] == 0xff && b[1] == 0xfe:
			s = decodeUTF16(b[2:], false)
		default:
			s = decodeUTF16(b, false)
		}
	case 2:
		s = decodeUTF16(b, true)
	case 3:
		s = strings.ToValidUTF8(string(b), "")
	default:
		return ""
	}
	s = strings.TrimLeft(s, "\ufeff")
	if i := strings.IndexByte(s, 0); i >= 0 {
		s = s[:i]
	}
	return cleanText(s)
}

func cleanText(s string) string {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "")
	}
	if len(s) > 300 {
		s = s[:300]
		for !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
	}
	return s
}

// fixMime returns a usable image mime type, sniffing the bytes when the tag is unhelpful.
func fixMime(mime string, magic []byte) string {
	mime = strings.TrimSpace(strings.ToLower(mime))
	switch mime {
	case "image/jpg":
		return "image/jpeg"
	case "image/jpeg", "image/png", "image/gif", "image/webp", "image/bmp":
		return mime
	}
	switch {
	case bytes.HasPrefix(magic, []byte{0xff, 0xd8}):
		return "image/jpeg"
	case bytes.HasPrefix(magic, []byte{0x89, 'P', 'N', 'G'}):
		return "image/png"
	case bytes.HasPrefix(magic, []byte("GIF")):
		return "image/gif"
	case bytes.HasPrefix(magic, []byte("RIFF")):
		return "image/webp"
	}
	return "image/jpeg"
}

func readFLAC(r io.ReaderAt, size int64) Meta {
	var out Meta
	bestArtType := -1
	p := int64(4)
	for guard := 0; guard < 128 && p+4 <= size; guard++ {
		h := readAt(r, p, 4)
		if len(h) < 4 {
			break
		}
		last := h[0]&0x80 != 0
		typ := h[0] & 0x7f
		n := be24(h[1:4])
		body := p + 4
		switch typ {
		case 4: // VORBIS_COMMENT
			if n <= maxTextFrame*4 {
				parseVorbisComments(readAt(r, body, n), &out)
			}
		case 6: // PICTURE
			if bestArtType != coverFront {
				if art, ptype := parseFLACPicture(r, body, n); art != nil && (out.Art == nil || ptype == coverFront) {
					out.Art, bestArtType = art, ptype
				}
			}
		}
		p = body + n
		if last {
			break
		}
	}
	return out
}

// parseVorbisComments reads TITLE= and ARTIST= from a Vorbis comment block
// (also used by Ogg Vorbis/Opus; all lengths little-endian).
func parseVorbisComments(b []byte, out *Meta) {
	le := binary.LittleEndian
	if len(b) < 8 {
		return
	}
	q := 4 + int(le.Uint32(b))
	if q+4 > len(b) || q < 4 {
		return
	}
	count := int(le.Uint32(b[q:]))
	q += 4
	for i := 0; i < count && q+4 <= len(b); i++ {
		l := int(le.Uint32(b[q:]))
		q += 4
		if l < 0 || q+l > len(b) {
			return
		}
		kv := string(b[q : q+l])
		q += l
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		switch strings.ToUpper(k) {
		case "TITLE":
			if out.Title == "" {
				out.Title = cleanText(strings.ToValidUTF8(v, ""))
			}
		case "ARTIST":
			if out.Artist == "" {
				out.Artist = cleanText(strings.ToValidUTF8(v, ""))
			}
		}
	}
}

func parseFLACPicture(r io.ReaderAt, body, n int64) (*ArtRef, int) {
	be := binary.BigEndian
	peek := n
	if peek > picHeaderPeek {
		peek = picHeaderPeek
	}
	b := readAt(r, body, peek)
	need := func(q, k int) bool { return q >= 0 && q+k <= len(b) }
	if !need(0, 8) {
		return nil, -1
	}
	ptype := int(be.Uint32(b))
	q := 4
	ml := int(be.Uint32(b[q:]))
	q += 4
	if !need(q, ml+4) {
		return nil, -1
	}
	mime := string(b[q : q+ml])
	q += ml
	dl := int(be.Uint32(b[q:]))
	q += 4 + dl + 16 // description, then width/height/depth/colours
	if !need(q, 4) {
		return nil, -1
	}
	il := int64(be.Uint32(b[q:]))
	q += 4
	imgStart := body + int64(q)
	if il <= minArtBytes || imgStart+il > body+n {
		return nil, -1
	}
	return &ArtRef{Offset: imgStart, Length: il, Mime: fixMime(mime, readAt(r, imgStart, 4))}, ptype
}
