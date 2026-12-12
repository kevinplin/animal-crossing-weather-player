# Animal Crossing Weather Player

A small music player for home. It plays a looping song for the current hour and the local weather, the way the hourly music works on the island. You add your own audio files. The app ships no music.

Everything is in one file, `index.html` (HTML, CSS, JS and an inlined copy of howler.js 2.2.4). You can open it straight from disk, or serve it with Docker.

## Features

- Add MP3, WAV, OGG or FLAC files with the **Add music** button or by dropping them onto the page.
- Or point the Docker container at a music folder on your NAS or computer. Every browser that opens the app sees those songs, with nothing to upload.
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
docker run -d --name animal-crossing-weather-player -p 4664:80 -v "/path/to/music:/music:ro" --restart unless-stopped animal-crossing-weather-player
```

### Music folder

The container serves whatever folder you mount at `/music`. The app reads it when the page opens, every 30 minutes, and when you press **Rescan** in the Music list. Subfolders are included, and the same file-name rules apply.

- By default `docker-compose.yml` mounts `./music`, a `music` folder next to the compose file. Put your songs there.
- To use a folder somewhere else, change the left side of the `volumes` line to its full path, for example `"/volume1/Music/Animal Crossing:/music:ro"`.
- `:ro` mounts it read-only. The app can't change or delete your files.
- Folder songs show a **Folder** badge in the list. To remove one, delete or move the file, then press **Rescan**. Hour and weather changes you make with the tag button are saved in the browser.
- nginx runs as root inside the container so it can read NAS folders that only their owner can read. The mount is read-only.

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
    volumes:
      # Your music folder (left side) is shown to the app as /music (read-only).
      # ./music is a "music" folder next to this file. To use a folder elsewhere
      # on the NAS, put its full path on the left, for example:
      #   - "/volume1/Music/Animal Crossing:/music:ro"
      - "./music:/music:ro"
    restart: unless-stopped
```

## Notes

- **Location on other devices.** Browsers share your device location only on `https://` or `localhost`. If you open the app over your home network (for example `http://192.168.1.20:4664`), use the town search instead, or put the container behind an HTTPS reverse proxy.
- **Added songs are kept per browser.** Songs added with **Add music** live in that browser's storage (IndexedDB), so each device needs them added once. Songs in the music folder work on every device.
- Weather updates every 15 minutes and when you come back to the tab.

## Licence

howler.js is © James Simpson / GoldFire Studios, MIT licence. Animal Crossing is a trademark of Nintendo. This is an unofficial fan-made player for music you supply.
