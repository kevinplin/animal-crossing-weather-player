package library

import "testing"

func TestParseNameTags(t *testing.T) {
	ip := func(i int) *int { return &i }
	cases := []struct {
		name    string
		hour    *int
		weather string
	}{
		{"3 PM (Rainy).mp3", ip(15), Rainy},
		{"5am sunny.flac", ip(5), Sunny},
		{"17h snowy.ogg", ip(17), Snowy},
		{"1700 snow.wav", ip(17), Snowy},
		{"12 AM.mp3", ip(0), ""},
		{"12 PM.mp3", ip(12), ""},
		{"11 p.m. storm.mp3", ip(23), Rainy},
		{"9:00pm.mp3", ip(21), ""},
		{"Morning walk.mp3", nil, ""},
		{"5 pmx 3pm.mp3", ip(15), ""}, // "pmx" is not a time
		{"Track 12000.mp3", nil, ""},  // 1200 followed by a digit is not a time
		{"23:00 clear.ogg", ip(23), Sunny},
		{"13 PM.mp3", nil, ""}, // not a 12-hour time
		{"drizzle.mp3", nil, Rainy},
	}
	for _, c := range cases {
		h, w := ParseNameTags(c.name)
		switch {
		case (h == nil) != (c.hour == nil), h != nil && *h != *c.hour:
			t.Errorf("%q: hour = %v, want %v", c.name, deref(h), deref(c.hour))
		}
		got := ""
		if w != nil {
			got = *w
		}
		if got != c.weather {
			t.Errorf("%q: weather = %q, want %q", c.name, got, c.weather)
		}
	}
}

func deref(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestSafeFileName(t *testing.T) {
	cases := map[string]string{
		"../../etc/passwd.mp3": "passwd.mp3",
		`C:\Users\me\song.mp3`: "song.mp3",
		".hidden.mp3":          "hidden.mp3",
		"a:b*c?.flac":          "a_b_c_.flac",
		"  spaced .ogg  ":      "spaced .ogg",
	}
	for in, want := range cases {
		if got := SafeFileName(in); got != want {
			t.Errorf("SafeFileName(%q) = %q, want %q", in, got, want)
		}
	}
}
