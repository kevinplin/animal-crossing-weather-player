# Animal Crossing Weather Player

A small music player for home. It plays a looping song for the current hour and the local weather, the way the hourly music works on the island. You add your own audio files. The app ships no music.

It has two parts:

- A small **Go server** (standard library only) that reads your music folder, keeps songs you add through the page, remembers song hours, playlist order and your location for every device, and looks up the weather.
- The **web page** (HTML, CSS, JS and a copy of howler.js 2.2.4), built into the server, so the app is one program with no outside files.

## Features

- Point the Docker container at a music folder on your NAS or computer. Every browser that opens the app sees those songs, with nothing to upload.
- Or add MP3, WAV, OGG or FLAC files with the **Add music** button or by dropping them onto the page. They are saved on the server, so every device gets them.
- **Hourly mode** picks the song for the current hour and weather, loops it, and crossfades to the next song when the hour or the weather changes.
- **Playlist mode** plays your list in order, with shuffle and repeat (off / all / one).
- Live weather from [open-meteo.com](https://open-meteo.com) (no API key), looked up by the server and cached for 10 minutes. Set the location once with your device location or a town search; every device uses it. The **Live / Sunny / Rainy / Snowy** switch lets you force a weather on one device.
- Shows embedded album art (MP3 ID3 and FLAC). Songs without art get a drawn scene for the hour and weather.
- Frequency-bar visualizer (Web Audio `AnalyserNode`).
- Media Session support: keyboard media keys, lock screen and notification controls.
- Shared by every device (saved on the server): the songs, the hour and weather you set per song, the playlist order and the location.
- Kept per device (in the browser): volume, mode, shuffle/repeat, forced weather, last song and position.

## Naming your files

The hour and weather come from the file name. You can also change them per song with the tag button in the list; **Use file name** undoes that.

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

Then open http://localhost:4664. To change the port, edit the left number in `ports` (for example `"5000:4664"`).

Without Compose:

```bash
docker build -t animal-crossing-weather-player .
```

```bash
docker run -d --name animal-crossing-weather-player -p 4664:4664 -v "/path/to/music:/music:ro" -v "/path/to/data:/data" --restart unless-stopped animal-crossing-weather-player
```

### Music folder

The container serves whatever folder you mount at `/music`. The server reads it at start, every 30 minutes (`RESCAN_INTERVAL`), and when you press **Rescan** in the Music list. Subfolders are included (up to 6 deep), and the same file-name rules apply. Title, artist and album art are read from the files' tags (MP3 ID3 and FLAC).

- By default `docker-compose.yml` mounts `./music`, a `music` folder next to the compose file. Put your songs there.
- To use a folder somewhere else, change the left side of the `volumes` line to its full path, for example `"/volume1/Music/Animal Crossing:/music:ro"`.
- `:ro` mounts it read-only. The app can't change or delete your files.
- Folder songs show a **Folder** badge in the list. To remove one, delete or move the file, then press **Rescan**. Hour and weather changes you make with the tag button are saved by the server; the files are not changed.
- The server runs as root inside the container so it can read NAS folders that only their owner can read. The mount is read-only.

### Data folder

`/data` holds what the app saves:

- `uploads/`: songs added with **Add music**.
- `state.json`: song hours and weather you set, the playlist order and the location.

`docker-compose.yml` mounts `./data`, a `data` folder next to it. Keep it to keep your added songs and settings when you update the image.

### Settings

Set these as `environment:` entries in `docker-compose.yml` (or as flags when running the program directly):

| Variable | Default | What it does |
|---|---|---|
| `RESCAN_INTERVAL` | `30m` | How often to look for new songs in the music folder. `0` turns it off. |
| `UPLOADS` | `true` | `false` turns off adding and removing songs through the page. |
| `MAX_UPLOAD_MB` | `1024` | Largest song that can be added through the page. |
| `MAX_SONGS` | `3000` | Most songs read from the music folder. |
| `LOG_LEVEL` | `info` | `debug` also logs every request. |
| `ADDR` | `:4664` | Address the server listens on inside the container. |
| `MUSIC_DIR` / `DATA_DIR` | `/music` / `/data` | Folders inside the container. |

## Run without Docker

You need Go 1.22 or newer.

```bash
go run . -music "/path/to/music" -data ./data
```

Then open http://localhost:4664. Run `go test ./...` to run the tests. While working on the page, add `-web ./web` to serve it from disk, so changes show on reload without rebuilding.

## How it fits together

| Path | What it is |
|---|---|
| `main.go` | Settings, startup, background rescans, graceful shutdown. |
| `internal/library` | Finds songs, reads tags and album art, file-name hours, uploads. |
| `internal/store` | `state.json`: song hours, playlist order, location. |
| `internal/weather` | open-meteo.com weather and place search, with caching. |
| `internal/api` | The HTTP API and the web page. |
| `web/` | The page: `index.html`, `app.css`, `app.js`, `vendor/howler.min.js`. |

API (all JSON):

| Request | Does |
|---|---|
| `GET /api/library` | All songs in playlist order, plus music folder status. |
| `POST /api/library/rescan` | Read the music folder again. |
| `POST /api/tracks` | Add songs (multipart form, field `files`). |
| `PATCH /api/tracks/{id}` | Set `{"hour": 0-23 or null, "weather": "sunny" / "rainy" / "snowy" or null}`, or `{"reset": true}`. |
| `DELETE /api/tracks/{id}` | Remove an added song (music folder songs can't be removed). |
| `DELETE /api/tracks?source=upload` | Remove all added songs. |
| `GET /api/tracks/{id}/audio` | The song (supports seeking). |
| `GET /api/tracks/{id}/art` | Embedded album art. |
| `PUT /api/order` | Save the playlist order: `{"order": [ids]}`. |
| `GET` / `PUT /api/settings` | The shared location: `{"location": {"lat", "lon", "name"}}`. |
| `GET /api/weather?lat=&lon=&unit=c\|f` | Current weather (uses the saved location if `lat`/`lon` are left out). |
| `GET /api/geocode?q=` | Place search. |
| `GET /api/health` | For the Docker health check. |

## Notes

- **Location on other devices.** Browsers share your device location only on `https://` or `localhost`. If you open the app over your home network (for example `http://192.168.1.20:4664`), use the town search instead, or put the container behind an HTTPS reverse proxy.
- **No login.** Anyone who can open the page can add, retag and remove added songs (not music folder songs). Keep it on your home network, or put it behind a reverse proxy with a login. Set `UPLOADS=false` to stop changes to songs.
- **Moving from the old nginx version:** songs you added were kept in each browser and aren't moved over; add them again (or put them in the music folder). A location you set before is moved to the server the first time you open the page.
- Weather updates every 15 minutes and when you come back to the tab. The song list updates every 5 minutes and when you come back to the tab, so changes made on another device show up.

## Licence

This project is © 2026 Kevin Lin, released under the MIT licence (see [LICENSE](LICENSE)). It covers the code only, not any music you play with it.

howler.js is © James Simpson / GoldFire Studios, MIT licence. Animal Crossing is a trademark of Nintendo. This is an unofficial fan-made player for music you supply.
