# Animal Crossing Weather Player

A small music player for home. It plays a looping song for the current hour and the local weather, the way the hourly music works on the island. You add your own audio files. The app ships no music.

Everything is in one file, `index.html` (HTML, CSS, JS and an inlined copy of howler.js 2.2.4). You can open it straight from disk, or serve it with Docker.

## Features

- Add MP3, WAV, OGG or FLAC files with the **Add music** button or by dropping them onto the page.
- **Hourly mode** picks the song for the current hour and weather, loops it, and crossfades to the next song when the hour or the weather changes.
- **Playlist mode** plays your list in order, with shuffle and repeat (off / all / one).
- Live weather from [open-meteo.com](https://open-meteo.com) (no API key). Set the location with your device location or a town search. The **Live / Sunny / Rainy / Snowy** switch lets you force a weather.
- Shows embedded album art (MP3 ID3 and FLAC). Songs without art get a drawn scene for the hour and weather.
- Frequency-bar visualizer (Web Audio `AnalyserNode`).
- Media Session support: keyboard media keys, lock screen and notification controls.
- Remembers volume, mode, shuffle/repeat, playlist order, last song and position. Added songs are kept in the browser (IndexedDB), so you don't need to add them again on every visit.

## Naming your files

The hour and weather come from the file name. You can also change them per song with the tag button in the list.

| File name | Plays at |
|---|---|
| `3 PM (Rainy).mp3` | 3 PM when it rains |
| `5am sunny.flac` | 5 AM, sunny |
| `17h snowy.ogg` / `1700 snow.wav` | 5 PM when it snows |
| `Morning walk.mp3` | Any time (used when no song matches the hour) |

How a song is chosen: a song for this hour beats a song with no hour. For the weather, an exact match comes first, then a song with no weather, then the sunny version.

## Run with Docker

The repo includes a `docker-compose.yml`. From the repo folder:

```bash
docker compose up -d --build
```

Then open http://localhost:4664. To change the port, edit the left number in `ports` (for example `"5000:80"`).

Without Compose:

```bash
docker build -t animal-crossing-weather-player .
```

```bash
docker run -d --name animal-crossing-weather-player -p 4664:80 --restart unless-stopped animal-crossing-weather-player
```

### docker-compose.yml

The same file, if you'd rather paste it somewhere else (keep it next to `Dockerfile`, `nginx.conf` and `index.html`):

```yaml
services:
  animal-crossing-weather-player:
    build: .
    image: animal-crossing-weather-player:latest
    pull_policy: build
    container_name: animal-crossing-weather-player
    ports:
      - "4664:80"
    restart: unless-stopped
```

## Notes

- **Location on other devices.** Browsers share your device location only on `https://` or `localhost`. If you open the app over your home network (for example `http://192.168.1.20:4664`), use the town search instead, or put the container behind an HTTPS reverse proxy.
- **Songs are kept per browser.** IndexedDB storage belongs to one browser on one device. A phone and a laptop each need the songs added once.
- Weather updates every 15 minutes and when you come back to the tab.

## Licence

howler.js is © James Simpson / GoldFire Studios, MIT licence. Animal Crossing is a trademark of Nintendo. This is an unofficial fan-made player for music you supply.
