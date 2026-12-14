package library

import (
	"bytes"
	"testing"
)

func checkMeta(t *testing.T, data []byte, title, artist string) {
	t.Helper()
	m := ReadMeta(bytes.NewReader(data), int64(len(data)))
	if m.Title != title || m.Artist != artist {
		t.Fatalf("got title %q artist %q, want %q %q", m.Title, m.Artist, title, artist)
	}
	if m.Art == nil {
		t.Fatal("no art found")
	}
	got := data[m.Art.Offset : m.Art.Offset+m.Art.Length]
	if !bytes.Equal(got, FakeJPEG) || m.Art.Mime != "image/jpeg" {
		t.Fatalf("art points at the wrong bytes (mime %q, %d bytes)", m.Art.Mime, len(got))
	}
}

func TestID3v23(t *testing.T) {
	checkMeta(t, BuildID3(3, "Bubbly Café", "K.K.", FakeJPEG), "Bubbly Café", "K.K.")
}
func TestID3v24(t *testing.T) {
	checkMeta(t, BuildID3(4, "5 PM ☀", "Isabelle", FakeJPEG), "5 PM ☀", "Isabelle")
}
func TestFLACMeta(t *testing.T) {
	checkMeta(t, BuildFLAC("Rainy Day", "Tom", FakeJPEG), "Rainy Day", "Tom")
}

func TestNoTags(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("RIFF....WAVEfmt "), BuildID3(3, "x", "y", nil)[:12]} {
		m := ReadMeta(bytes.NewReader(data), int64(len(data)))
		if m.Art != nil {
			t.Fatalf("unexpected art in %q", data)
		}
	}
}

// Damaged tags must never panic.
func TestTruncatedTags(t *testing.T) {
	for _, full := range [][]byte{BuildID3(3, "a", "b", FakeJPEG), BuildID3(4, "a", "b", FakeJPEG), BuildFLAC("a", "b", FakeJPEG)} {
		for n := 0; n < len(full); n += 7 {
			data := full[:n]
			ReadMeta(bytes.NewReader(data), int64(len(data)))
		}
	}
}

func FuzzReadMeta(f *testing.F) {
	f.Add(BuildID3(3, "a", "b", FakeJPEG))
	f.Add(BuildFLAC("a", "b", FakeJPEG))
	f.Fuzz(func(t *testing.T, data []byte) {
		m := ReadMeta(bytes.NewReader(data), int64(len(data)))
		if m.Art != nil && (m.Art.Offset < 0 || m.Art.Length <= 0) {
			t.Fatalf("bad art ref %+v", m.Art)
		}
	})
}
