package api

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/kevinplin/animal-crossing-weather-player/internal/library"
	"github.com/kevinplin/animal-crossing-weather-player/internal/store"
	"github.com/kevinplin/animal-crossing-weather-player/internal/weather"
)

// wav returns a tiny valid WAV file (silence).
func wav() []byte {
	var b bytes.Buffer
	data := make([]byte, 800)
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+len(data)))
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, []any{uint32(16), uint16(1), uint16(1), uint32(8000), uint32(8000), uint16(1), uint16(8)})
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(len(data)))
	b.Write(data)
	return b.Bytes()
}

var jpeg = append([]byte{0xff, 0xd8, 0xff, 0xe0}, bytes.Repeat([]byte{7}, 300)...)

// mp3WithArt returns an ID3v2.3 tag (title, artist, picture) and a fake frame.
func mp3WithArt() []byte {
	frame := func(id string, body []byte) []byte {
		h := []byte(id)
		h = binary.BigEndian.AppendUint32(h, uint32(len(body)))
		return append(append(h, 0, 0), body...)
	}
	var fr []byte
	fr = append(fr, frame("TIT2", append([]byte{0}, "Island Tune"...))...)
	fr = append(fr, frame("TPE1", append([]byte{0}, "Totaka"...))...)
	apic := append([]byte{0}, "image/jpeg\x00\x03\x00"...)
	fr = append(fr, frame("APIC", append(apic, jpeg...))...)
	n := len(fr)
	tag := append([]byte("ID3\x03\x00\x00"), byte(n>>21&0x7f), byte(n>>14&0x7f), byte(n>>7&0x7f), byte(n&0x7f))
	tag = append(tag, fr...)
	return append(tag, append([]byte{0xff, 0xfb, 0x90, 0x00}, make([]byte, 500)...)...)
}

type env struct {
	t        *testing.T
	srv      *httptest.Server
	lib      *library.Library
	music    string
	data     string
	upstream *httptest.Server
	calls    int
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, music: t.TempDir(), data: t.TempDir()}
	write := func(rel string, b []byte) {
		p := filepath.Join(e.music, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("3 PM (Rainy).wav", wav())
	write("sub/17h snowy.wav", wav())
	write("Tagged.mp3", mp3WithArt())
	write(".hidden/secret.wav", wav())
	write("@eaDir/thumb.wav", wav())
	write("notes.txt", []byte("hi"))

	st, err := store.Open(filepath.Join(e.data, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	up := filepath.Join(e.data, "uploads")
	os.MkdirAll(up, 0o755)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	e.lib = library.New(library.Options{MusicDir: e.music, UploadDir: up, Store: st, Log: log})
	if _, err := e.lib.Rescan(); err != nil {
		t.Fatal(err)
	}

	e.upstream = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.calls++
		if strings.Contains(r.URL.Path, "search") {
			io.WriteString(w, `{"results":[{"name":"Kyoto","admin1":"Kyoto","country":"Japan","latitude":35.02,"longitude":135.76}]}`)
			return
		}
		if r.URL.Query().Get("temperature_unit") == "fahrenheit" {
			io.WriteString(w, `{"current":{"temperature_2m":50.4,"weather_code":63,"is_day":1}}`)
			return
		}
		io.WriteString(w, `{"current":{"temperature_2m":10.4,"weather_code":63,"is_day":1}}`)
	}))
	t.Cleanup(e.upstream.Close)
	wc := weather.New()
	wc.ForecastURL = e.upstream.URL + "/forecast"
	wc.GeocodeURL = e.upstream.URL + "/search"

	web := fstest.MapFS{
		"index.html": {Data: []byte("<!DOCTYPE html><title>app</title>")},
		"app.js":     {Data: []byte("console.log(1)")},
	}
	s := &Server{Lib: e.lib, Store: st, Weather: wc, Web: web, Log: log, MaxUpload: 1 << 20, Version: "test"}
	e.srv = httptest.NewServer(s.Handler())
	t.Cleanup(e.srv.Close)
	return e
}

func (e *env) do(method, path string, body any, out any) *http.Response {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rd)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			e.t.Fatalf("%s %s: %v (%s)", method, path, err, b)
		}
	}
	return res
}

func (e *env) library() libraryResponse {
	var lib libraryResponse
	e.do("GET", "/api/library", nil, &lib)
	return lib
}

func find(tracks []library.Track, name string) library.Track {
	for _, t := range tracks {
		if t.Name == name {
			return t
		}
	}
	return library.Track{}
}

func TestLibraryListing(t *testing.T) {
	e := newEnv(t)
	lib := e.library()
	if len(lib.Tracks) != 3 {
		t.Fatalf("want 3 songs (hidden, NAS and non-audio files skipped), got %d: %+v", len(lib.Tracks), lib.Tracks)
	}
	if !lib.Folder.Available || lib.Folder.Count != 3 || !lib.Uploads.Enabled {
		t.Fatalf("bad status %+v %+v", lib.Folder, lib.Uploads)
	}
	rainy := find(lib.Tracks, "3 PM (Rainy).wav")
	if rainy.Hour == nil || *rainy.Hour != 15 || *rainy.Weather != "rainy" || rainy.Source != "folder" || rainy.Tagged {
		t.Fatalf("bad tags: %+v", rainy)
	}
	snowy := find(lib.Tracks, "17h snowy.wav")
	if snowy.Path != "sub/17h snowy.wav" || *snowy.Hour != 17 {
		t.Fatalf("bad subfolder song: %+v", snowy)
	}
	tagged := find(lib.Tracks, "Tagged.mp3")
	if tagged.Title != "Island Tune" || tagged.Artist != "Totaka" || tagged.ArtURL == "" || tagged.Hour != nil {
		t.Fatalf("bad meta: %+v", tagged)
	}

	// Art is served straight from the file.
	res, err := http.Get(e.srv.URL + "/" + tagged.ArtURL)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.Header.Get("Content-Type") != "image/jpeg" || !bytes.Equal(b, jpeg) {
		t.Fatalf("art: %s, %d bytes", res.Header.Get("Content-Type"), len(b))
	}
}

func TestAudioRange(t *testing.T) {
	e := newEnv(t)
	tr := find(e.library().Tracks, "3 PM (Rainy).wav")
	req, _ := http.NewRequest("GET", e.srv.URL+"/"+tr.URL, nil)
	req.Header.Set("Range", "bytes=0-3")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusPartialContent || string(b) != "RIFF" || res.Header.Get("Content-Type") != "audio/wav" {
		t.Fatalf("range: %d %q %s", res.StatusCode, b, res.Header.Get("Content-Type"))
	}
	if r := e.do("GET", "/api/tracks/nope/audio", nil, nil); r.StatusCode != 404 {
		t.Fatalf("unknown song: %d", r.StatusCode)
	}
}

func TestTagsAndOrder(t *testing.T) {
	e := newEnv(t)
	tr := find(e.library().Tracks, "Tagged.mp3")

	var got library.Track
	if r := e.do("PATCH", "/api/tracks/"+tr.ID, map[string]any{"hour": 8, "weather": "snowy"}, &got); r.StatusCode != 200 {
		t.Fatalf("patch: %d", r.StatusCode)
	}
	if *got.Hour != 8 || *got.Weather != "snowy" || !got.Tagged {
		t.Fatalf("patch result %+v", got)
	}
	// "Any hour, any weather" is a real choice, not "no choice".
	e.do("PATCH", "/api/tracks/"+tr.ID, map[string]any{"hour": nil, "weather": nil}, &got)
	if got.Hour != nil || got.Weather != nil || !got.Tagged {
		t.Fatalf("any/any: %+v", got)
	}
	for _, bad := range []map[string]any{{"hour": 24}, {"weather": "foggy"}, {"hour": "3"}, {"bogus": 1}} {
		if r := e.do("PATCH", "/api/tracks/"+tr.ID, bad, nil); r.StatusCode != 400 {
			t.Fatalf("%v: want 400, got %d", bad, r.StatusCode)
		}
	}
	rainy := find(e.library().Tracks, "3 PM (Rainy).wav")
	e.do("PATCH", "/api/tracks/"+rainy.ID, map[string]any{"hour": 1}, nil)
	e.do("PATCH", "/api/tracks/"+rainy.ID, map[string]any{"reset": true}, &got)
	if *got.Hour != 15 || got.Tagged {
		t.Fatalf("reset should go back to the file name: %+v", got)
	}

	// Order
	lib := e.library()
	ids := []string{lib.Tracks[2].ID, lib.Tracks[0].ID, lib.Tracks[1].ID}
	if r := e.do("PUT", "/api/order", map[string]any{"order": ids}, nil); r.StatusCode != 204 {
		t.Fatalf("order: %d", r.StatusCode)
	}
	lib = e.library()
	for i, id := range ids {
		if lib.Tracks[i].ID != id {
			t.Fatalf("order not kept: %v", lib.Tracks)
		}
	}

	// Saved state survives a restart.
	st, err := store.Open(filepath.Join(e.data, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if o, ok := st.Override(tr.ID); !ok || o.Hour != nil {
		t.Fatalf("override not saved: %+v %v", o, ok)
	}
	if len(st.Order()) != 3 {
		t.Fatalf("order not saved: %v", st.Order())
	}
}

func upload(t *testing.T, url string, files map[string][]byte) (*http.Response, map[string]json.RawMessage) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for name, data := range files {
		w, _ := mw.CreateFormFile("files", name)
		w.Write(data)
	}
	mw.Close()
	res, err := http.Post(url+"/api/tracks", mw.FormDataContentType(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]json.RawMessage
	json.NewDecoder(res.Body).Decode(&out)
	return res, out
}

func TestUploadAndDelete(t *testing.T) {
	e := newEnv(t)
	res, out := upload(t, e.srv.URL, map[string][]byte{
		"../../5 AM sunny.wav": wav(),
		"fake.mp3":             []byte("<html>not audio</html>"),
		"doc.pdf":              []byte("%PDF"),
	})
	if res.StatusCode != 201 {
		t.Fatalf("upload: %d %s", res.StatusCode, out["error"])
	}
	var added []library.Track
	var rej []rejected
	json.Unmarshal(out["added"], &added)
	json.Unmarshal(out["rejected"], &rej)
	if len(added) != 1 || len(rej) != 2 {
		t.Fatalf("added %+v rejected %+v", added, rej)
	}
	a := added[0]
	if a.Name != "5 AM sunny.wav" || a.Source != "upload" || *a.Hour != 5 {
		t.Fatalf("bad upload %+v", a)
	}
	if _, err := os.Stat(filepath.Join(e.data, "uploads", "5 AM sunny.wav")); err != nil {
		t.Fatal("upload not stored safely inside the uploads folder:", err)
	}
	// Same name again gets a new file name.
	_, out = upload(t, e.srv.URL, map[string][]byte{"5 AM sunny.wav": wav()})
	json.Unmarshal(out["added"], &added)
	if added[0].Name != "5 AM sunny (2).wav" {
		t.Fatalf("duplicate name: %q", added[0].Name)
	}
	if n := len(e.library().Tracks); n != 5 {
		t.Fatalf("want 5 songs, got %d", n)
	}
	// Leftover temp files are cleaned up.
	ents, _ := os.ReadDir(filepath.Join(e.data, "uploads"))
	for _, de := range ents {
		if strings.HasPrefix(de.Name(), ".upload-") {
			t.Fatalf("temp file left behind: %s", de.Name())
		}
	}

	// Too large
	res, _ = upload(t, e.srv.URL, map[string][]byte{"big.wav": append(wav(), make([]byte, 2<<20)...)})
	if res.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("big upload: %d", res.StatusCode)
	}

	// Folder songs can't be deleted; uploads can.
	folderSong := find(e.library().Tracks, "Tagged.mp3")
	if r := e.do("DELETE", "/api/tracks/"+folderSong.ID, nil, nil); r.StatusCode != 403 {
		t.Fatalf("delete folder song: %d", r.StatusCode)
	}
	if r := e.do("DELETE", "/api/tracks/"+a.ID, nil, nil); r.StatusCode != 204 {
		t.Fatalf("delete upload: %d", r.StatusCode)
	}
	if find(e.library().Tracks, "5 AM sunny.wav").ID != "" {
		t.Fatal("deleted upload still listed")
	}
	if r := e.do("DELETE", "/api/tracks", nil, nil); r.StatusCode != 400 {
		t.Fatalf("clear without source: %d", r.StatusCode)
	}
	var cleared map[string]int
	e.do("DELETE", "/api/tracks?source=upload", nil, &cleared)
	if cleared["removed"] != 1 || len(e.library().Tracks) != 3 {
		t.Fatalf("clear: %v", cleared)
	}
	if _, err := os.Stat(filepath.Join(e.music, "Tagged.mp3")); err != nil {
		t.Fatal("music folder was touched")
	}
}

func TestRescan(t *testing.T) {
	e := newEnv(t)
	os.WriteFile(filepath.Join(e.music, "new 6am.ogg"), append([]byte("OggS"), make([]byte, 100)...), 0o644)
	os.Remove(filepath.Join(e.music, "3 PM (Rainy).wav"))
	var res struct {
		library.ScanResult
		Tracks []library.Track `json:"tracks"`
	}
	e.do("POST", "/api/library/rescan", nil, &res)
	if res.Added != 1 || res.Removed != 1 || len(res.Tracks) != 3 {
		t.Fatalf("rescan: %+v", res)
	}
}

func TestSettingsAndWeather(t *testing.T) {
	e := newEnv(t)
	var w weather.Report
	if r := e.do("GET", "/api/weather", nil, nil); r.StatusCode != 404 {
		t.Fatalf("weather without location: %d", r.StatusCode)
	}
	var s settings
	if r := e.do("PUT", "/api/settings", map[string]any{"location": map[string]any{"lat": 35.02, "lon": 135.76, "name": "Kyoto"}}, &s); r.StatusCode != 200 || s.Location.Name != "Kyoto" {
		t.Fatalf("settings: %d %+v", r.StatusCode, s)
	}
	if r := e.do("PUT", "/api/settings", map[string]any{"location": map[string]any{"lat": 135, "lon": 0}}, nil); r.StatusCode != 400 {
		t.Fatalf("bad coords: %d", r.StatusCode)
	}
	e.do("GET", "/api/weather", nil, &w)
	if w.Kind != "rainy" || w.Temp != 10 || w.Unit != "°C" || w.Icon != "rain" {
		t.Fatalf("weather: %+v", w)
	}
	e.do("GET", "/api/weather?lat=35.02&lon=135.76&unit=f", nil, &w)
	if w.Temp != 50 || w.Unit != "°F" {
		t.Fatalf("weather °F: %+v", w)
	}
	calls := e.calls
	e.do("GET", "/api/weather?lat=35.021&lon=135.761", nil, &w)
	if e.calls != calls {
		t.Fatal("nearby lookup should come from the cache")
	}
	if r := e.do("GET", "/api/weather?lat=abc&lon=1", nil, nil); r.StatusCode != 400 {
		t.Fatalf("bad lat: %d", r.StatusCode)
	}
	var g struct{ Results []weather.Place }
	e.do("GET", "/api/geocode?q=kyoto", nil, &g)
	if len(g.Results) != 1 || g.Results[0].Label != "Kyoto, Kyoto, Japan" {
		t.Fatalf("geocode: %+v", g)
	}
	if r := e.do("GET", "/api/geocode?q=", nil, nil); r.StatusCode != 400 {
		t.Fatalf("empty search: %d", r.StatusCode)
	}

	// Upstream down: an earlier answer stands in, marked stale.
	e.upstream.Close()
	wc := weather.New()
	wc.ForecastURL = e.upstream.URL
	if _, err := wc.Current(context.Background(), 1, 1, false); err == nil {
		t.Fatal("expected an error with no cached answer")
	}
}

func TestStaleWeather(t *testing.T) {
	up := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up {
			http.Error(w, "down", 503)
			return
		}
		io.WriteString(w, `{"current":{"temperature_2m":-2,"weather_code":71,"is_day":0}}`)
	}))
	defer srv.Close()
	wc := weather.New()
	wc.ForecastURL = srv.URL
	wc.TTL = time.Nanosecond
	r, err := wc.Current(context.Background(), 1, 1, false)
	if err != nil || r.Kind != "snowy" || r.Stale {
		t.Fatalf("%+v %v", r, err)
	}
	up = false
	r, err = wc.Current(context.Background(), 1, 1, false)
	if err != nil || !r.Stale || r.Kind != "snowy" {
		t.Fatalf("stale: %+v %v", r, err)
	}
}

func TestStaticAndHeaders(t *testing.T) {
	e := newEnv(t)
	get := func(p string) (*http.Response, string) {
		res, err := http.Get(e.srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		return res, string(b)
	}
	res, body := get("/")
	if res.StatusCode != 200 || !strings.Contains(body, "<title>app") {
		t.Fatalf("index: %d %q", res.StatusCode, body)
	}
	if res.Header.Get("Content-Security-Policy") == "" || res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing security headers")
	}
	if res, body = get("/some/page"); res.StatusCode != 200 || !strings.Contains(body, "<title>app") {
		t.Fatalf("app fallback: %d", res.StatusCode)
	}
	if res, _ = get("/missing.js"); res.StatusCode != 404 {
		t.Fatalf("missing asset: %d", res.StatusCode)
	}
	if res, _ = get("/app.js"); !strings.HasPrefix(res.Header.Get("Content-Type"), "text/javascript") {
		t.Fatalf("js content type: %s", res.Header.Get("Content-Type"))
	}
	if res, _ = get("/api/nope"); res.StatusCode != 404 || !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("unknown api: %d", res.StatusCode)
	}
	if res, _ = get("/../../etc/passwd"); res.StatusCode == 200 && strings.Contains(body, "root:") {
		t.Fatal("path traversal")
	}
}
