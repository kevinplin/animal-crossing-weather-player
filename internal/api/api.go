// Package api is the HTTP server: the JSON API under /api/ and the web page.
package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/kevinplin/animal-crossing-weather-player/internal/library"
	"github.com/kevinplin/animal-crossing-weather-player/internal/store"
	"github.com/kevinplin/animal-crossing-weather-player/internal/weather"
)

// Server holds what the handlers need.
type Server struct {
	Lib       *library.Library
	Store     *store.Store
	Weather   *weather.Client
	Web       fs.FS // the page: index.html, app.js, ...
	Log       *slog.Logger
	MaxUpload int64 // largest upload request in bytes
	Version   string
}

// Handler returns the server's http.Handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/library", s.getLibrary)
	mux.HandleFunc("POST /api/library/rescan", s.rescan)
	mux.HandleFunc("POST /api/tracks", s.upload)
	mux.HandleFunc("DELETE /api/tracks", s.deleteUploads)
	mux.HandleFunc("PATCH /api/tracks/{id}", s.setTags)
	mux.HandleFunc("DELETE /api/tracks/{id}", s.deleteTrack)
	mux.HandleFunc("GET /api/tracks/{id}/audio", s.audio)
	mux.HandleFunc("GET /api/tracks/{id}/art", s.art)
	mux.HandleFunc("PUT /api/order", s.setOrder)
	mux.HandleFunc("GET /api/settings", s.getSettings)
	mux.HandleFunc("PUT /api/settings", s.putSettings)
	mux.HandleFunc("GET /api/weather", s.weather)
	mux.HandleFunc("GET /api/geocode", s.geocode)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "no such API endpoint")
	})
	mux.Handle("/", s.static())
	return s.middleware(mux)
}

// ---- helpers ---------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) serverError(w http.ResponseWriter, r *http.Request, err error) {
	s.Log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "something went wrong on the server")
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}

func (s *Server) libraryErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, library.ErrNotFound):
		writeError(w, http.StatusNotFound, "song not found (it may have been removed; try Rescan)")
	case errors.Is(err, library.ErrReadOnly):
		writeError(w, http.StatusForbidden, err.Error())
	default:
		s.serverError(w, r, err)
	}
}

// ---- library ---------------------------------------------------------------

type libraryResponse struct {
	Tracks  []library.Track      `json:"tracks"`
	Folder  library.FolderStatus `json:"folder"`
	Uploads struct {
		Enabled  bool  `json:"enabled"`
		MaxBytes int64 `json:"maxBytes"`
	} `json:"uploads"`
}

func (s *Server) library() libraryResponse {
	var res libraryResponse
	res.Tracks = s.Lib.Tracks()
	res.Folder = s.Lib.Status()
	res.Uploads.Enabled = s.Lib.UploadsEnabled()
	res.Uploads.MaxBytes = s.MaxUpload
	return res
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": s.Version})
}

func (s *Server) getLibrary(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.library())
}

func (s *Server) rescan(w http.ResponseWriter, r *http.Request) {
	res, err := s.Lib.Rescan()
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		library.ScanResult
		libraryResponse
	}{res, s.library()})
}

// ---- uploads ---------------------------------------------------------------

type rejected struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// looksLikeAudio checks the first bytes of a file against its format.
func looksLikeAudio(format string, head []byte) bool {
	if bytes.HasPrefix(head, []byte("ID3")) {
		return format == "mp3" || format == "flac" || format == "wav"
	}
	switch format {
	case "mp3":
		return len(head) >= 2 && head[0] == 0xff && head[1]&0xe0 == 0xe0
	case "wav":
		return len(head) >= 12 && (string(head[:4]) == "RIFF" || string(head[:4]) == "RIFX") && string(head[8:12]) == "WAVE"
	case "ogg":
		return bytes.HasPrefix(head, []byte("OggS"))
	case "flac":
		return bytes.HasPrefix(head, []byte("fLaC"))
	}
	return false
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	if !s.Lib.UploadsEnabled() {
		writeError(w, http.StatusForbidden, "adding songs is turned off on this server")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.MaxUpload)
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "send the songs as multipart/form-data")
		return
	}
	var added []library.Track
	var skipped []rejected
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("upload is larger than the server allows (%d MB)", s.MaxUpload>>20))
				return
			}
			writeError(w, http.StatusBadRequest, "upload was interrupted")
			return
		}
		if part.FormName() != "files" || part.FileName() == "" {
			part.Close()
			continue
		}
		t, reason, err := s.saveUploadPart(part)
		part.Close()
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("upload is larger than the server allows (%d MB)", s.MaxUpload>>20))
				return
			}
			s.serverError(w, r, err)
			return
		}
		if reason != "" {
			skipped = append(skipped, rejected{part.FileName(), reason})
			continue
		}
		added = append(added, t)
	}
	if added == nil {
		added = []library.Track{}
	}
	if skipped == nil {
		skipped = []rejected{}
	}
	status := http.StatusCreated
	if len(added) == 0 {
		status = http.StatusOK
	}
	writeJSON(w, status, struct {
		Added    []library.Track `json:"added"`
		Rejected []rejected      `json:"rejected"`
		libraryResponse
	}{added, skipped, s.library()})
}

// saveUploadPart writes one uploaded file. A non-empty reason means the file
// was refused (and nothing was kept); err is for server-side failures.
func (s *Server) saveUploadPart(part *multipart.Part) (library.Track, string, error) {
	name := library.SafeFileName(part.FileName())
	format := library.FormatOf(name)
	if name == "" || format == "" {
		return library.Track{}, "unsupported format (use MP3, WAV, OGG or FLAC)", nil
	}
	tmp, err := os.CreateTemp(s.Lib.UploadDir(), ".upload-*")
	if err != nil {
		return library.Track{}, "", err
	}
	defer os.Remove(tmp.Name()) // no-op once it has been renamed
	head := make([]byte, 12)
	n, err := io.ReadFull(part, head)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		tmp.Close()
		return library.Track{}, "", err
	}
	head = head[:n]
	if !looksLikeAudio(format, head) {
		tmp.Close()
		io.Copy(io.Discard, part)
		return library.Track{}, "not a valid ." + strings.TrimPrefix(filepath.Ext(name), ".") + " file", nil
	}
	if _, err := tmp.Write(head); err != nil {
		tmp.Close()
		return library.Track{}, "", err
	}
	if _, err := io.Copy(tmp, part); err != nil {
		tmp.Close()
		return library.Track{}, "", err
	}
	if err := tmp.Close(); err != nil {
		return library.Track{}, "", err
	}
	t, err := s.Lib.SaveUpload(tmp.Name(), name)
	return t, "", err
}

func (s *Server) deleteUploads(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("source") != library.SourceUpload {
		writeError(w, http.StatusBadRequest, "only uploaded songs can be cleared (?source=upload)")
		return
	}
	n, err := s.Lib.DeleteUploads()
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"removed": n})
}

// ---- one song --------------------------------------------------------------

func (s *Server) setTags(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Hour    json.RawMessage `json:"hour"`
		Weather json.RawMessage `json:"weather"`
		Reset   bool            `json:"reset"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	id := r.PathValue("id")
	if body.Reset {
		t, err := s.Lib.ResetTags(id)
		if err != nil {
			s.libraryErr(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, t)
		return
	}
	var tags store.Tags
	if len(body.Hour) > 0 && string(body.Hour) != "null" {
		var h int
		if err := json.Unmarshal(body.Hour, &h); err != nil || h < 0 || h > 23 {
			writeError(w, http.StatusBadRequest, "hour must be 0-23 or null")
			return
		}
		tags.Hour = &h
	}
	if len(body.Weather) > 0 && string(body.Weather) != "null" {
		var wx string
		if err := json.Unmarshal(body.Weather, &wx); err != nil || !library.ValidWeather(wx) {
			writeError(w, http.StatusBadRequest, `weather must be "sunny", "rainy", "snowy" or null`)
			return
		}
		tags.Weather = &wx
	}
	t, err := s.Lib.SetTags(id, tags)
	if err != nil {
		s.libraryErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) deleteTrack(w http.ResponseWriter, r *http.Request) {
	if err := s.Lib.Delete(r.PathValue("id")); err != nil {
		s.libraryErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

var audioTypes = map[string]string{
	"mp3": "audio/mpeg", "wav": "audio/wav", "ogg": "audio/ogg", "flac": "audio/flac",
}

func (s *Server) audio(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	t, err := s.Lib.Track(id)
	if err != nil {
		s.libraryErr(w, r, err)
		return
	}
	fh, info, err := s.Lib.Open(id)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			err = library.ErrNotFound
		}
		s.libraryErr(w, r, err)
		return
	}
	defer fh.Close()
	w.Header().Set("Content-Type", audioTypes[t.Format])
	w.Header().Set("Cache-Control", "no-cache")
	// ServeContent handles Range requests (seeking) and If-Modified-Since.
	http.ServeContent(w, r, "", info.ModTime(), fh)
}

func (s *Server) art(w http.ResponseWriter, r *http.Request) {
	rd, mimeType, mod, closeFn, err := s.Lib.Art(r.PathValue("id"))
	if err != nil {
		s.libraryErr(w, r, err)
		return
	}
	defer closeFn()
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeContent(w, r, "", mod, rd)
}

// ---- order & settings ------------------------------------------------------

func (s *Server) setOrder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Order []string `json:"order"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if len(body.Order) > 200000 {
		writeError(w, http.StatusBadRequest, "order is too long")
		return
	}
	if err := s.Store.SetOrder(body.Order, s.Lib.Known); err != nil {
		s.serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type settings struct {
	Location *store.Location `json:"location"`
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, settings{Location: s.Store.Location()})
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	var body settings
	if !readJSON(w, r, &body) {
		return
	}
	if l := body.Location; l != nil {
		if !weather.ValidCoords(l.Lat, l.Lon) {
			writeError(w, http.StatusBadRequest, "location has invalid coordinates")
			return
		}
		l.Name = strings.TrimSpace(l.Name)
		if len(l.Name) > 120 {
			l.Name = l.Name[:120]
		}
		if l.Name == "" {
			l.Name = "My location"
		}
	}
	if err := s.Store.SetLocation(body.Location); err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, settings{Location: s.Store.Location()})
}

// ---- weather ---------------------------------------------------------------

func (s *Server) weather(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var lat, lon float64
	if q.Has("lat") || q.Has("lon") {
		var err1, err2 error
		lat, err1 = strconv.ParseFloat(q.Get("lat"), 64)
		lon, err2 = strconv.ParseFloat(q.Get("lon"), 64)
		if err1 != nil || err2 != nil || !weather.ValidCoords(lat, lon) {
			writeError(w, http.StatusBadRequest, "lat and lon must be valid coordinates")
			return
		}
	} else if loc := s.Store.Location(); loc != nil {
		lat, lon = loc.Lat, loc.Lon
	} else {
		writeError(w, http.StatusNotFound, "no location set")
		return
	}
	rep, err := s.Weather.Current(r.Context(), lat, lon, q.Get("unit") == "f")
	if err != nil {
		s.Log.Warn("weather lookup failed", "err", err)
		writeError(w, http.StatusBadGateway, "couldn't reach the weather service")
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) geocode(w http.ResponseWriter, r *http.Request) {
	places, err := s.Weather.Search(r.Context(), r.URL.Query().Get("q"))
	if errors.Is(err, weather.ErrBadRequest) {
		writeError(w, http.StatusBadRequest, "enter a town or city (up to 100 characters)")
		return
	}
	if err != nil {
		s.Log.Warn("place search failed", "err", err)
		writeError(w, http.StatusBadGateway, "couldn't reach the place search service")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": places})
}

// ---- web page & middleware -------------------------------------------------

func (s *Server) static() http.Handler {
	files := http.FileServer(http.FS(s.Web))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		if st, err := fs.Stat(s.Web, name); err != nil || st.IsDir() {
			// Unknown page paths get the app (like nginx's try_files ... /index.html).
			if path.Ext(name) != "" {
				http.NotFound(w, r)
				return
			}
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}
		if ct := mime.TypeByExtension(path.Ext(name)); ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		// Always fetch the latest page after an image update.
		w.Header().Set("Cache-Control", "no-cache")
		files.ServeHTTP(w, r)
	})
}

const csp = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; media-src 'self' blob:; connect-src 'self'; " +
	"object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'self'"

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (r *statusRecorder) WriteHeader(code int) { r.status = code; r.ResponseWriter.WriteHeader(code) }
func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += int64(n)
	return n, err
}
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", csp)
		rec := &statusRecorder{ResponseWriter: w}
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				s.Log.Error("panic", "path", r.URL.Path, "panic", v)
				if rec.status == 0 {
					writeError(rec, http.StatusInternalServerError, "something went wrong on the server")
				}
			}
			if r.URL.Path != "/api/health" {
				s.Log.Debug("request", "method", r.Method, "path", r.URL.Path, "status", rec.status,
					"bytes", rec.bytes, "dur", time.Since(start).Round(time.Millisecond))
			}
		}()
		next.ServeHTTP(rec, r)
	})
}
