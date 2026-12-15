package library

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Formats maps a file extension to the audio format the player uses.
var Formats = map[string]string{
	"mp3": "mp3", "wav": "wav", "ogg": "ogg", "oga": "ogg", "flac": "flac",
}

// FormatOf returns the format for a file name, or "" if it is not supported.
func FormatOf(name string) string {
	return Formats[strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))]
}

// Weather kinds a song can be tagged with.
const (
	Sunny = "sunny"
	Rainy = "rainy"
	Snowy = "snowy"
)

// ValidWeather reports whether w is one of the weather kinds.
func ValidWeather(w string) bool { return w == Sunny || w == Rainy || w == Snowy }

var (
	// "3 PM", "5am", "11 p.m.", "9:00pm"
	reAmPm = regexp.MustCompile(`(?i)(?:^|[^\d])(\d{1,2})(?::00)?\s*([ap])\.?\s*m`)
	// "17h", "1700", "17:00"
	re24h   = regexp.MustCompile(`(?i)(?:^|[^\d])([01]?\d|2[0-3])(?::00|h|00)`)
	reSnow  = regexp.MustCompile(`(?i)snow`)
	reRain  = regexp.MustCompile(`(?i)rain|storm|drizzle`)
	reSunny = regexp.MustCompile(`(?i)sun|clear|fair`)
)

func isASCIILetter(c byte) bool { return (c|0x20) >= 'a' && (c|0x20) <= 'z' }
func isDigit(c byte) bool       { return c >= '0' && c <= '9' }

// ParseNameTags guesses the hour (0-23) and weather from a file name such as
// "5 PM (Rainy).mp3", "17h snowy.flac" or "1700 sunny.ogg". Either result is
// nil when the name does not say.
func ParseNameTags(name string) (hour *int, weather *string) {
	base := strings.TrimSuffix(name, filepath.Ext(name))

	// 12-hour clock. The "m" must not run into another letter ("5 pmx" is not a time).
	for _, m := range reAmPm.FindAllStringSubmatchIndex(base, -1) {
		if end := m[1]; end < len(base) && isASCIILetter(base[end]) {
			continue
		}
		h, _ := strconv.Atoi(base[m[2]:m[3]])
		if h >= 1 && h <= 12 {
			h %= 12
			if strings.EqualFold(base[m[4]:m[5]], "p") {
				h += 12
			}
			hour = &h
		}
		break
	}
	// 24-hour clock, not followed by another digit.
	if hour == nil {
		for _, m := range re24h.FindAllStringSubmatchIndex(base, -1) {
			if end := m[1]; end < len(base) && isDigit(base[end]) {
				continue
			}
			h, _ := strconv.Atoi(base[m[2]:m[3]])
			hour = &h
			break
		}
	}

	var w string
	switch {
	case reSnow.MatchString(base):
		w = Snowy
	case reRain.MatchString(base):
		w = Rainy
	case reSunny.MatchString(base):
		w = Sunny
	}
	if w != "" {
		weather = &w
	}
	return hour, weather
}
