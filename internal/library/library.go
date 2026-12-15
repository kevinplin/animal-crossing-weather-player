// Package library finds the songs the player can play: the music folder
// (read-only, usually mounted from a NAS) and songs uploaded through the app.
package library

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/kevinplin/animal-crossing-weather-player/internal/store"
)

// Song sources.
const (
	SourceFolder = "folder"
	SourceUpload = "upload"
)

// ErrNotFound is returned for an unknown song id.
var ErrNotFound = errors.New("song not found")

// ErrReadOnly is returned when changing a song in the read-only music folder.
var ErrReadOnly = errors.New("songs in the music folder can't be removed from the app; delete or move the file instead")

// Track is one song as the web page sees it.
type Track struct {
	ID      string  `json:"id"`
	Source  string  `json:"source"`
	Path    string  `json:"path"` // relative to its folder, with forward slashes
	Name    string  `json:"name"` // file name
	Format  string  `json:"format"`
	Size    int64   `json:"size"`
	Title   string  `json:"title"`
	Artist  string  `json:"artist"`
	Hour    *int    `json:"hour"`
	Weather *string `json:"weather"`
	Tagged  bool    `json:"tagged"` // hour/weather were set in the app (not from the file name)
	URL     string  `json:"url"`
	ArtURL  string  `json:"artUrl,omitempty"`
	ArtMime string  `json:"artMime,omitempty"`
}

// file is a song found on disk.
type file struct {
	id, source, rel, abs, format string
	size                         int64
	mod                          time.Time
	meta                         Meta
}

type cacheKey struct {
	abs  string
	size int64
	mod  int64
}

// Options configure a Library.
type Options struct {
	MusicDir  string // read-only music folder ("" for none)
	UploadDir string // where uploaded songs are kept ("" disables uploads)
	MaxSongs  int    // limit for the music folder
	MaxDepth  int    // how deep to look in subfolders
	Store     *store.Store
	Log       *slog.Logger
}

// FolderStatus describes the music folder for the page.
type FolderStatus struct {
	Available bool      `json:"available"`
	Scanning  bool      `json:"scanning"`
	Count     int       `json:"count"`
	Truncated bool      `json:"truncated"`
	LastScan  time.Time `json:"lastScan"`
	Error     string    `json:"error,omitempty"`
}

// ScanResult says what changed in a rescan.
type ScanResult struct {
	Added   int `json:"added"`
	Removed int `json:"removed"`
}

// Library is safe for concurrent use.
type Library struct {
	opt   Options
	store *store.Store
	log   *slog.Logger

	scanMu sync.Mutex // one scan at a time

	mu      sync.RWMutex
	folder  []*file
	uploads []*file
	byID    map[string]*file
	status  FolderStatus
	cache   map[cacheKey]Meta

	// upMu serialises changes to the uploads folder and installing its list,
	// so a rescan never puts back a stale uploads list.
	upMu sync.Mutex
}

// New makes a Library. Call Rescan to fill it.
func New(opt Options) *Library {
	if opt.MaxSongs <= 0 {
		opt.MaxSongs = 3000
	}
	if opt.MaxDepth <= 0 {
		opt.MaxDepth = 6
	}
	if opt.Log == nil {
		opt.Log = slog.Default()
	}
	return &Library{opt: opt, store: opt.Store, log: opt.Log, byID: map[string]*file{}, cache: map[cacheKey]Meta{}}
}

// UploadsEnabled reports whether songs can be added through the app.
func (l *Library) UploadsEnabled() bool { return l.opt.UploadDir != "" }

func makeID(source, rel string) string {
	sum := sha256.Sum256([]byte(source + "\x00" + rel))
	prefix := "f"
	if source == SourceUpload {
		prefix = "u"
	}
	return prefix + hex.EncodeToString(sum[:10])
}

// skipName matches hidden files and NAS system folders.
func skipName(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	switch strings.ToLower(name) {
	case "@eadir", "#recycle", "#snapshot", "$recycle.bin", "lost+found":
		return true
	}
	return strings.HasPrefix(name, "$RECYCLE")
}

// walk lists the supported audio files under root.
func (l *Library) walk(root, source string, limit, maxDepth int) (found []*file, truncated bool, err error) {
	if _, err := os.Stat(root); err != nil {
		return nil, false, err
	}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == root {
				return err
			}
			l.log.Warn("skipping unreadable path", "path", p, "err", err)
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if p == root {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if skipName(d.Name()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if strings.Count(rel, string(filepath.Separator)) >= maxDepth {
				return fs.SkipDir
			}
			return nil
		}
		format := FormatOf(d.Name())
		if format == "" {
			return nil
		}
		info, err := os.Stat(p) // follows symlinks, unlike d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		if len(found) >= limit {
			truncated = true
			return fs.SkipAll
		}
		relSlash := filepath.ToSlash(rel)
		found = append(found, &file{
			id: makeID(source, relSlash), source: source, rel: relSlash, abs: p,
			format: format, size: info.Size(), mod: info.ModTime(),
		})
		return nil
	})
	return found, truncated, err
}

// readMetas fills in tags, reusing what earlier scans read when the file is unchanged.
func (l *Library) readMetas(files []*file) {
	jobs := make(chan *file)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range jobs {
				key := cacheKey{f.abs, f.size, f.mod.UnixNano()}
				l.mu.RLock()
				m, ok := l.cache[key]
				l.mu.RUnlock()
				if !ok {
					m = readMetaFile(f.abs, f.size)
				}
				f.meta = m
			}
		}()
	}
	for _, f := range files {
		jobs <- f
	}
	close(jobs)
	wg.Wait()
}

func readMetaFile(abs string, size int64) Meta {
	fh, err := os.Open(abs)
	if err != nil {
		return Meta{}
	}
	defer fh.Close()
	return ReadMeta(fh, size)
}

// Rescan reads the music folder and the uploads folder again.
func (l *Library) Rescan() (ScanResult, error) {
	l.scanMu.Lock()
	defer l.scanMu.Unlock()

	l.mu.Lock()
	l.status.Scanning = true
	l.mu.Unlock()

	var folder []*file
	var truncated bool
	var folderErr error
	if l.opt.MusicDir != "" {
		folder, truncated, folderErr = l.walk(l.opt.MusicDir, SourceFolder, l.opt.MaxSongs, l.opt.MaxDepth)
		if folderErr != nil {
			l.log.Warn("music folder not readable", "dir", l.opt.MusicDir, "err", folderErr)
			folder = nil
		} else {
			sort.Slice(folder, func(i, j int) bool { return lessPath(folder[i].rel, folder[j].rel) })
			l.readMetas(folder)
		}
	}
	l.upMu.Lock()
	defer l.upMu.Unlock()
	uploads, err := l.scanUploads()
	if err != nil {
		l.log.Warn("uploads folder not readable", "dir", l.opt.UploadDir, "err", err)
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	old := l.byID
	var res ScanResult
	l.installLocked(folder, uploads)
	for id := range l.byID {
		if old[id] == nil {
			res.Added++
		}
	}
	for id := range old {
		if l.byID[id] == nil {
			res.Removed++
		}
	}
	l.status = FolderStatus{
		Available: l.opt.MusicDir != "" && folderErr == nil,
		Count:     len(folder),
		Truncated: truncated,
		LastScan:  time.Now(),
	}
	if folderErr != nil && l.opt.MusicDir != "" {
		l.status.Error = "The music folder can't be read. Check the volume in docker-compose.yml."
	}
	if truncated {
		l.log.Warn("music folder has more songs than the limit; the rest are skipped", "limit", l.opt.MaxSongs)
	}
	return res, nil
}

func (l *Library) scanUploads() ([]*file, error) {
	if l.opt.UploadDir == "" {
		return nil, nil
	}
	up, _, err := l.walk(l.opt.UploadDir, SourceUpload, 100000, 1)
	if err != nil {
		return nil, err
	}
	sort.Slice(up, func(i, j int) bool {
		if !up[i].mod.Equal(up[j].mod) {
			return up[i].mod.Before(up[j].mod)
		}
		return up[i].rel < up[j].rel
	})
	l.readMetas(up)
	return up, nil
}

// installLocked swaps in new file lists and rebuilds the tag cache.
func (l *Library) installLocked(folder, uploads []*file) {
	l.folder, l.uploads = folder, uploads
	l.byID = make(map[string]*file, len(folder)+len(uploads))
	cache := make(map[cacheKey]Meta, len(folder)+len(uploads))
	for _, list := range [][]*file{folder, uploads} {
		for _, f := range list {
			l.byID[f.id] = f
			cache[cacheKey{f.abs, f.size, f.mod.UnixNano()}] = f.meta
		}
	}
	l.cache = cache
}

func lessPath(a, b string) bool {
	la, lb := strings.ToLower(a), strings.ToLower(b)
	if la != lb {
		return la < lb
	}
	return a < b
}

// Status returns the music folder status.
func (l *Library) Status() FolderStatus {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.status
}

// Known reports whether id is a song that exists right now.
func (l *Library) Known(id string) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.byID[id] != nil
}

func (l *Library) track(f *file) Track {
	t := Track{
		ID: f.id, Source: f.source, Path: f.rel, Name: path.Base(f.rel), Format: f.format, Size: f.size,
		Title: f.meta.Title, Artist: f.meta.Artist,
		URL: "api/tracks/" + f.id + "/audio",
	}
	if f.meta.Art != nil {
		t.ArtURL = fmt.Sprintf("api/tracks/%s/art?v=%d", f.id, f.mod.Unix())
		t.ArtMime = f.meta.Art.Mime
	}
	if o, ok := l.store.Override(f.id); ok {
		t.Hour, t.Weather, t.Tagged = o.Hour, o.Weather, true
	} else {
		t.Hour, t.Weather = ParseNameTags(t.Name)
	}
	return t
}

// Tracks returns every song in playlist order: the saved order first, then
// songs not in it yet (music folder by path, then uploads oldest first).
func (l *Library) Tracks() []Track {
	l.mu.RLock()
	all := make([]*file, 0, len(l.folder)+len(l.uploads))
	all = append(all, l.folder...)
	all = append(all, l.uploads...)
	l.mu.RUnlock()

	pos := map[string]int{}
	for i, id := range l.store.Order() {
		pos[id] = i
	}
	rank := func(f *file) int {
		if p, ok := pos[f.id]; ok {
			return p
		}
		return 1 << 30
	}
	sort.SliceStable(all, func(i, j int) bool { return rank(all[i]) < rank(all[j]) })

	out := make([]Track, len(all))
	for i, f := range all {
		out[i] = l.track(f)
	}
	return out
}

// Track returns one song.
func (l *Library) Track(id string) (Track, error) {
	l.mu.RLock()
	f := l.byID[id]
	l.mu.RUnlock()
	if f == nil {
		return Track{}, ErrNotFound
	}
	return l.track(f), nil
}

// SetTags saves when a song plays. It works for folder songs too: the music
// folder stays untouched, the choice is stored in the app's data.
func (l *Library) SetTags(id string, t store.Tags) (Track, error) {
	if !l.Known(id) {
		return Track{}, ErrNotFound
	}
	if err := l.store.SetOverride(id, t); err != nil {
		return Track{}, err
	}
	return l.Track(id)
}

// ResetTags goes back to the hour and weather from the file name.
func (l *Library) ResetTags(id string) (Track, error) {
	if !l.Known(id) {
		return Track{}, ErrNotFound
	}
	if err := l.store.DeleteOverride(id); err != nil {
		return Track{}, err
	}
	return l.Track(id)
}

// Open returns the audio file of a song.
func (l *Library) Open(id string) (*os.File, os.FileInfo, error) {
	l.mu.RLock()
	f := l.byID[id]
	l.mu.RUnlock()
	if f == nil {
		return nil, nil, ErrNotFound
	}
	fh, err := os.Open(f.abs)
	if err != nil {
		return nil, nil, err
	}
	info, err := fh.Stat()
	if err != nil {
		fh.Close()
		return nil, nil, err
	}
	return fh, info, nil
}

// Art returns a reader for a song's embedded picture.
func (l *Library) Art(id string) (io.ReadSeeker, string, time.Time, func() error, error) {
	l.mu.RLock()
	f := l.byID[id]
	l.mu.RUnlock()
	if f == nil || f.meta.Art == nil {
		return nil, "", time.Time{}, nil, ErrNotFound
	}
	fh, err := os.Open(f.abs)
	if err != nil {
		return nil, "", time.Time{}, nil, err
	}
	a := f.meta.Art
	return io.NewSectionReader(fh, a.Offset, a.Length), a.Mime, f.mod, fh.Close, nil
}

// Delete removes an uploaded song.
func (l *Library) Delete(id string) error {
	l.mu.RLock()
	f := l.byID[id]
	l.mu.RUnlock()
	if f == nil {
		return ErrNotFound
	}
	if f.source != SourceUpload {
		return ErrReadOnly
	}
	l.upMu.Lock()
	defer l.upMu.Unlock()
	if err := os.Remove(f.abs); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := l.store.Forget(id); err != nil {
		return err
	}
	return l.refreshUploads()
}

// DeleteUploads removes every uploaded song and returns how many there were.
func (l *Library) DeleteUploads() (int, error) {
	l.upMu.Lock()
	defer l.upMu.Unlock()
	l.mu.RLock()
	up := append([]*file(nil), l.uploads...)
	l.mu.RUnlock()
	ids := make([]string, 0, len(up))
	var firstErr error
	for _, f := range up {
		if err := os.Remove(f.abs); err != nil && !errors.Is(err, os.ErrNotExist) {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		ids = append(ids, f.id)
	}
	if err := l.store.Forget(ids...); err != nil && firstErr == nil {
		firstErr = err
	}
	if err := l.refreshUploads(); err != nil && firstErr == nil {
		firstErr = err
	}
	return len(ids), firstErr
}

// refreshUploads rescans the uploads folder (caller holds l.upMu).
func (l *Library) refreshUploads() error {
	up, err := l.scanUploads()
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.installLocked(l.folder, up)
	return nil
}

// SafeFileName turns an uploaded file name into one that is safe to store.
func SafeFileName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = path.Base(name)
	name = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r), strings.ContainsRune(`/\:*?"<>|`, r):
			return '_'
		}
		return r
	}, name)
	name = strings.TrimLeft(strings.TrimSpace(name), ".")
	if len(name) > 180 {
		ext := filepath.Ext(name)
		if len(ext) > 10 {
			ext = ""
		}
		cut := 180 - len(ext)
		for cut > 0 && !utf8.RuneStart(name[cut]) {
			cut--
		}
		name = name[:cut] + ext
	}
	return name
}

// SaveUpload stores an uploaded song. tmp is a fully written file in the
// uploads folder; it is renamed to a free name based on name.
func (l *Library) SaveUpload(tmp, name string) (Track, error) {
	if l.opt.UploadDir == "" {
		return Track{}, errors.New("uploads are turned off")
	}
	l.upMu.Lock()
	defer l.upMu.Unlock()
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	final := name
	for i := 2; ; i++ {
		if _, err := os.Lstat(filepath.Join(l.opt.UploadDir, final)); errors.Is(err, os.ErrNotExist) {
			break
		}
		if i > 999 {
			return Track{}, errors.New("too many files with this name")
		}
		final = fmt.Sprintf("%s (%d)%s", stem, i, ext)
	}
	if err := os.Rename(tmp, filepath.Join(l.opt.UploadDir, final)); err != nil {
		return Track{}, err
	}
	if err := l.refreshUploads(); err != nil {
		return Track{}, err
	}
	id := makeID(SourceUpload, final)
	l.mu.RLock()
	f := l.byID[id]
	l.mu.RUnlock()
	if f == nil {
		return Track{}, ErrNotFound
	}
	return l.track(f), nil
}

// UploadDir returns the uploads folder ("" when uploads are off).
func (l *Library) UploadDir() string { return l.opt.UploadDir }
