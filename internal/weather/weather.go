// Package weather looks up the current weather and place names on
// open-meteo.com (no API key) and caches the answers, so many devices on the
// home network share one lookup.
package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Defaults for open-meteo.com.
const (
	DefaultForecastURL = "https://api.open-meteo.com/v1/forecast"
	DefaultGeocodeURL  = "https://geocoding-api.open-meteo.com/v1/search"
)

// Report is the current weather, already mapped to the music's weather kind.
type Report struct {
	Code      int       `json:"code"`
	Temp      int       `json:"temp"`
	Unit      string    `json:"unit"` // "°C" or "°F"
	IsDay     bool      `json:"isDay"`
	Kind      string    `json:"kind"` // sunny | rainy | snowy
	Desc      string    `json:"desc"`
	Icon      string    `json:"icon"`
	FetchedAt time.Time `json:"fetchedAt"`
	Stale     bool      `json:"stale,omitempty"` // the service was unreachable; this is an older answer
}

// Place is a geocoding result.
type Place struct {
	Name    string  `json:"name"`
	Admin1  string  `json:"admin1,omitempty"`
	Country string  `json:"country,omitempty"`
	Label   string  `json:"label"`
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
}

// ErrBadRequest is returned for invalid coordinates or queries.
var ErrBadRequest = errors.New("bad request")

// Client is safe for concurrent use.
type Client struct {
	HTTP        *http.Client
	ForecastURL string
	GeocodeURL  string
	TTL         time.Duration // how long a weather answer is fresh
	StaleFor    time.Duration // how long an old answer may stand in when the service is down

	mu      sync.Mutex
	reports map[string]*entry[Report]
	places  map[string]*entry[[]Place]
}

type entry[T any] struct {
	mu  sync.Mutex // one upstream request per key at a time
	val T
	at  time.Time
	ok  bool
}

// New returns a Client for open-meteo.com.
func New() *Client {
	return &Client{
		HTTP:        &http.Client{Timeout: 10 * time.Second},
		ForecastURL: DefaultForecastURL,
		GeocodeURL:  DefaultGeocodeURL,
		TTL:         10 * time.Minute,
		StaleFor:    3 * time.Hour,
		reports:     map[string]*entry[Report]{},
		places:      map[string]*entry[[]Place]{},
	}
}

func getEntry[T any](c *Client, m map[string]*entry[T], key string) *entry[T] {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := m[key]
	if e == nil {
		if len(m) > 500 { // keep the cache small
			for k := range m {
				delete(m, k)
			}
		}
		e = &entry[T]{}
		m[key] = e
	}
	return e
}

// Describe maps a WMO weather code to a description, an icon and the music's weather kind.
func Describe(code int, isDay bool) (desc, icon, kind string) {
	pick := func(day, night string) string {
		if isDay {
			return day
		}
		return night
	}
	switch {
	case code == 0:
		return "Clear", pick("sun", "moon"), "sunny"
	case code <= 2:
		return "Partly cloudy", pick("partly", "cloud"), "sunny"
	case code == 3:
		return "Cloudy", "cloud", "sunny"
	case code == 45 || code == 48:
		return "Foggy", "fog", "sunny"
	case code >= 51 && code <= 57:
		return "Drizzle", "rain", "rainy"
	case code >= 61 && code <= 67:
		return "Rain", "rain", "rainy"
	case code >= 71 && code <= 77:
		return "Snow", "snow", "snowy"
	case code >= 80 && code <= 82:
		return "Showers", "rain", "rainy"
	case code == 85 || code == 86:
		return "Snow showers", "snow", "snowy"
	case code >= 95:
		return "Thunderstorm", "storm", "rainy"
	}
	return "Weather", "cloud", "sunny"
}

// ValidCoords reports whether lat/lon are real coordinates.
func ValidCoords(lat, lon float64) bool {
	return !math.IsNaN(lat) && !math.IsNaN(lon) && lat >= -90 && lat <= 90 && lon >= -180 && lon <= 180
}

// Current returns the weather at lat/lon. fahrenheit picks the temperature unit.
func (c *Client) Current(ctx context.Context, lat, lon float64, fahrenheit bool) (Report, error) {
	if !ValidCoords(lat, lon) {
		return Report{}, ErrBadRequest
	}
	unit := "celsius"
	if fahrenheit {
		unit = "fahrenheit"
	}
	// ~1 km grid: nearby devices share one cache entry.
	key := fmt.Sprintf("%.2f,%.2f,%s", lat, lon, unit)
	e := getEntry(c, c.reports, key)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ok && time.Since(e.at) < c.TTL {
		return e.val, nil
	}

	q := url.Values{}
	q.Set("latitude", fmt.Sprintf("%.3f", lat))
	q.Set("longitude", fmt.Sprintf("%.3f", lon))
	q.Set("current", "temperature_2m,weather_code,is_day")
	q.Set("timezone", "auto")
	if fahrenheit {
		q.Set("temperature_unit", "fahrenheit")
	}
	var data struct {
		Current struct {
			Temp  float64 `json:"temperature_2m"`
			Code  int     `json:"weather_code"`
			IsDay int     `json:"is_day"`
		} `json:"current"`
	}
	err := c.getJSON(ctx, c.ForecastURL+"?"+q.Encode(), &data)
	if err != nil {
		if e.ok && time.Since(e.at) < c.StaleFor {
			r := e.val
			r.Stale = true
			return r, nil
		}
		return Report{}, err
	}
	r := Report{
		Code: data.Current.Code, Temp: int(math.Round(data.Current.Temp)),
		Unit: "°C", IsDay: data.Current.IsDay == 1, FetchedAt: time.Now().UTC(),
	}
	if fahrenheit {
		r.Unit = "°F"
	}
	r.Desc, r.Icon, r.Kind = Describe(r.Code, r.IsDay)
	e.val, e.at, e.ok = r, time.Now(), true
	return r, nil
}

// Search finds places by name.
func (c *Client) Search(ctx context.Context, name string) ([]Place, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return nil, ErrBadRequest
	}
	key := strings.ToLower(name)
	e := getEntry(c, c.places, key)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ok && time.Since(e.at) < 24*time.Hour {
		return e.val, nil
	}
	q := url.Values{}
	q.Set("name", name)
	q.Set("count", "6")
	q.Set("language", "en")
	q.Set("format", "json")
	var data struct {
		Results []struct {
			Name      string  `json:"name"`
			Admin1    string  `json:"admin1"`
			Country   string  `json:"country"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"results"`
	}
	if err := c.getJSON(ctx, c.GeocodeURL+"?"+q.Encode(), &data); err != nil {
		return nil, err
	}
	out := make([]Place, 0, len(data.Results))
	for _, r := range data.Results {
		parts := []string{}
		for _, s := range []string{r.Name, r.Admin1, r.Country} {
			if s != "" {
				parts = append(parts, s)
			}
		}
		out = append(out, Place{
			Name: r.Name, Admin1: r.Admin1, Country: r.Country,
			Label: strings.Join(parts, ", "), Lat: r.Latitude, Lon: r.Longitude,
		})
	}
	e.val, e.at, e.ok = out, time.Now(), true
	return out, nil
}

func (c *Client) getJSON(ctx context.Context, u string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "weather-player/1.0")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
		return fmt.Errorf("weather service: HTTP %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(v)
}
