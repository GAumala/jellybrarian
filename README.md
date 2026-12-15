# jellybrarian

HTTP server for managing media files and organizing them into Jellyfin library directories via hard links.

## Requirements

- Go 1.22+
- All media and Jellyfin directories must be on the **same filesystem** (hard link requirement)

The `ffmpeg` and `ffprobe` executables are optional. The server starts without them, but the audio extraction and media inspection endpoints return an error until the corresponding tools are installed.

## Build

```bash
go build -o jellybrarian .
```

That's it. Produces a single self-contained binary with no runtime dependencies.

## Test

```bash
go test ./...
```

### Cross-compile for Linux (e.g. Raspberry Pi)

```bash
# 64-bit ARM (Raspberry Pi 4)
GOOS=linux GOARCH=arm64 go build -o jellybrarian .

# 64-bit x86
GOOS=linux GOARCH=amd64 go build -o jellybrarian .
```

## Configuration

Copy and edit `config.toml`. 

| Key | Required | Description |
|-----|----------|-------------|
| `source` | **yes** | Root containing source files that are hard-linked into library directories. Must exist as a directory. |
| `jellyfin_music` | no | Music library root(s). Omit if you only use movies/TV. |
| `jellyfin_movies` | no | Movie library root(s). |
| `jellyfin_tv` | no | TV library root(s). |

Each `jellyfin_*` value may be either a **single string** or a **TOML array of strings** if you have multiple library roots for that type:

```toml
source = "/mnt/hdd0/source"

jellyfin_music  = "/mnt/hdd0/jellyfin/music"
jellyfin_movies = "/mnt/ssd/jellyfin/movies"
jellyfin_tv     = ["/mnt/hdd0/jellyfin/tv", "/mnt/hdd0/jellyfin/anime"]
```

Validation on startup:

- Every configured path must exist and be a directory.
- Empty strings are not allowed inside a `jellyfin_*` list.
- An empty list (`jellyfin_tv = []`) or omitting a key means you are not using that library type from the API (endpoints that need that list will return an error).

## Authentication

Set `JELLYBRARIAN_AUTH_TOKEN` to require authentication for every endpoint. An
unset or empty value disables authentication. For local use, copy `.env.example`
to the gitignored `.env` file; Docker can load it with `--env-file .env`.

Authenticated requests can provide the token in either of these headers:

```bash
curl -H "Authorization: Bearer $JELLYBRARIAN_AUTH_TOKEN" http://localhost:8090/source/list
curl -H "X-Jellybrarian-Token: $JELLYBRARIAN_AUTH_TOKEN" http://localhost:8090/source/list
```

### Choosing a library at runtime (`lib-index`)

Most HTTP endpoints take an optional query parameter **`lib-index`** (integer, default **`0`**). It selects **which** path to use when `jellyfin_music`, `jellyfin_movies`, or `jellyfin_tv` is an array (or always `0` when there is only one path). **`GET /source/list` does not use `lib-index`** (it only lists `source`).

| Endpoint | Uses `jellyfin_*` |
|----------|-------------------|
| `GET /source/list` | — (`lib-index` ignored) |
| `GET /source/files` | — (`lib-index` ignored) |
| `GET /source/file` | — (`lib-index` ignored) |
| `PUT /source/file` | — (`lib-index` ignored) |
| `DELETE /source/file` | — (`lib-index` ignored) |
| `GET /source/ffprobe` | — (`lib-index` ignored) |
| `GET /source/audio` | — (`lib-index` ignored) |
| `GET /media/music/artists` | `jellyfin_music` |
| `GET /media/music/albums` | `jellyfin_music` |
| `GET /media/music/files` | `jellyfin_music` |
| `GET /media/music/file` | `jellyfin_music` |
| `GET /media/tv/titles` | `jellyfin_tv` |
| `GET /media/movies/titles` | `jellyfin_movies` |
| `GET /media/tv/files` | `jellyfin_tv` |
| `GET /media/movies/files` | `jellyfin_movies` |
| `GET /media/tv/file` | `jellyfin_tv` |
| `GET /media/movies/file` | `jellyfin_movies` |
| `GET /media/tv/ffprobe` | `jellyfin_tv` |
| `GET /media/movies/ffprobe` | `jellyfin_movies` |
| `GET /media/tv/audio` | `jellyfin_tv` |
| `GET /media/movies/audio` | `jellyfin_movies` |
| `GET /media/tv/clip` | `jellyfin_tv` |
| `GET /media/movies/clip` | `jellyfin_movies` |
| `PUT /media/music/add` | `jellyfin_music` |
| `PUT /media/artists/{artist}/organize` | `jellyfin_music` |
| `PUT /media/artists/{artist}/delist` | `jellyfin_music` |
| `PUT /media/tv/add` | `jellyfin_tv` |
| `PUT /media/tv/delist` | `jellyfin_tv` |
| `PUT /media/movies/add` | `jellyfin_movies` |
| `PUT /media/movies/delist` | `jellyfin_movies` |

## Run

```bash
./jellybrarian
```

Flags:

| Flag | Default | Description |
|------|---------|-------------|
| `-config` | `config.toml` | Path to config file |
| `-addr` | `:8090` | Listen address |

```bash
./jellybrarian -config /etc/jellybrarian/config.toml -addr :8090
```

## API

### `GET /source/list`

Lists entries in the **source** directory (`source` in config), sorted oldest → newest (newest at the bottom). Results can be filtered by keyword.
Useful for spotting recently added files that still need to be organized into Jellyfin.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `q`       | no       | Filter by space-separated keywords, case- and accent-insensitive. All keywords must appear in the entry name. When set, `q` takes precedence and `limit` is ignored. |
| `limit`   | no       | If `> 0` and `q` is not set, only the **most recent** `limit` entries are returned (after sorting). Default `0` means no limit. |
| `lib-index` | —      | Ignored for this route. |

```bash
curl http://localhost:8090/source/list
curl "http://localhost:8090/source/list?q=matrix"
curl "http://localhost:8090/source/list?limit=20"
```

```json
["Some Old Movie", "Another Thing", "Artist - New Album"]
```

---

### `GET /source/files`

Lists all files recursively under a direct child of the **source** directory.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `title` | yes | Name of a direct child folder under `source`. |
| `lib-index` | — | Ignored for this route. |

```bash
curl "http://localhost:8090/source/files?title=Breaking%20Bad"
```

Response:
```json
["/mnt/hdd0/source/Breaking Bad/episode-1.mkv", "/mnt/hdd0/source/Breaking Bad/episode-2.mkv"]
```

---

### `GET /source/file`

Fetches one file from the **source** directory for inspection. The `path` value should be an absolute path returned by `GET /source/files` and must refer to a file under the configured `source` root.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `path` | yes | Absolute file path under the configured `source` directory. |
| `lib-index` | — | Ignored for this route. |

The response body is the raw file contents. The endpoint supports normal HTTP content-type detection and range requests.

```bash
curl "http://localhost:8090/source/file?path=%2Fmnt%2Fhdd0%2Fsource%2FBreaking%20Bad%2Fepisode-1.mkv" \
  -o episode-1.mkv
```

---

### `PUT /source/file`

Uploads a file to the **source** directory. The target directory must already exist, and the target path must be an absolute path within the configured `source` root. Existing files are never overwritten.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `path` | yes | Absolute target file path under the configured `source` directory. |
| `lib-index` | — | Ignored for this route. |

The request body is written as the raw file contents. The endpoint returns **201 Created** on success and **409 Conflict** if the target file already exists.

This endpoint is also used to add sidecar files such as movie subtitles and music lyrics to an existing source directory. After uploading the sidecar, rerun the applicable movie add or artist organize endpoint to hard-link it into the selected library.

```bash
curl -X PUT "http://localhost:8090/source/file?path=%2Fmnt%2Fhdd0%2Fsource%2FBreaking%20Bad%2Fepisode-1.mkv" \
  --data-binary @episode-1.mkv
```

---

### `DELETE /source/file`

Deletes one regular file from the **source** directory. The target path must be an absolute path within the configured `source` root.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `path` | yes | Absolute file path under the configured `source` directory. |
| `lib-index` | — | Ignored for this route. |

The endpoint returns **204 No Content** on success, **404 Not Found** if the file does not exist, and **400 Bad Request** for directories or paths outside the source root.

```bash
curl -X DELETE "http://localhost:8090/source/file?path=%2Fmnt%2Fhdd0%2Fsource%2FBreaking%20Bad%2Fepisode-1.mkv"
```

---

### `GET /source/ffprobe`

Returns `ffprobe` metadata for one file under the configured **source** directory as JSON. The `path` value should be an absolute path returned by `GET /source/files`.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `path` | yes | Absolute file path under the configured `source` directory. |
| `lib-index` | — | Ignored for this route. |

```bash
curl "http://localhost:8090/source/ffprobe?path=%2Fmnt%2Fhdd0%2Fsource%2FBreaking%20Bad%2Fepisode-1.mkv"
```

---

### `GET /source/audio`

Extracts one audio stream from a video file under the configured **source** directory and streams it in the response. The `path` value should be an absolute path returned by `GET /source/files`.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `path` | yes | Absolute video file path under the configured `source` directory. |
| `type` | yes | `raw` to copy the stream without re-encoding, or `wav` to convert it to mono 22050 Hz WAV. |
| `stream` | yes | ffmpeg stream map, such as `0:1` or `0:a:1`. |
| `ext` | raw only | Output extension: `aac`, `ac3`, or `m4a`. |
| `lib-index` | — | Ignored for this route. |

The response is streamed directly from ffmpeg and is not written to the server filesystem. For `raw`, `aac` is written as ADTS and `m4a` as fragmented MP4, both with `-c:a copy`. For `wav`, ffmpeg uses `-ac 1 -ar 22050 -f wav`.

The exact ffmpeg commands used are listed in [Audio Extraction Commands](#audio-extraction-commands). The TV and movie audio endpoints build the same commands against their selected library roots.

```bash
curl "http://localhost:8090/source/audio?path=%2Fmnt%2Fhdd0%2Fsource%2Fmovie.mkv&type=raw&stream=0%3A1&ext=aac" \
  -o movie.aac
curl "http://localhost:8090/source/audio?path=%2Fmnt%2Fhdd0%2Fsource%2Fmovie.mkv&type=wav&stream=0%3A1" \
  -o movie.wav
```

---

### `GET /media/tv/titles`

Lists TV show titles (immediate subdirectory names under the selected **TV** library path), sorted alphabetically.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `q`       | no       | Filter by keywords: case- and accent-insensitive. All space-separated terms must appear in the title (e.g. `one piece` matches "ONE PIECE (2023)"). |
| `limit`   | no       | If `> 0` and `q` is not set, return only the most recently modified `limit` titles, sorted oldest to newest. When `q` is set, `limit` is ignored. |
| `lib-index` | no   | Which `jellyfin_tv` path to use (default `0`). |

```bash
curl http://localhost:8090/media/tv/titles
curl "http://localhost:8090/media/tv/titles?q=one%20piece"
curl "http://localhost:8090/media/tv/titles?limit=20"
curl "http://localhost:8090/media/tv/titles?lib-index=1"
```

```json
["Breaking Bad (2008)", "ONE PIECE (2023)", "Succession"]
```

---

### `GET /media/movies/titles`

Lists movie titles (immediate subdirectory names under the selected **movies** library path), sorted alphabetically.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `q`       | no       | Filter by keywords: case- and accent-insensitive. All space-separated terms must appear in the title. |
| `limit`   | no       | If `> 0` and `q` is not set, return only the most recently modified `limit` titles, sorted oldest to newest. When `q` is set, `limit` is ignored. |
| `lib-index` | no   | Which `jellyfin_movies` path to use (default `0`). |

```bash
curl http://localhost:8090/media/movies/titles
curl "http://localhost:8090/media/movies/titles?q=inception"
curl "http://localhost:8090/media/movies/titles?limit=20"
```

```json
["Inception (2010)", "The Lord of the Rings (2001)"]
```

---

### `GET /media/tv/files`

Lists all files recursively under an existing TV show folder in the selected **TV** Jellyfin library.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `title` | yes | Exact show folder name (a direct child of the selected library path). |
| `lib-index` | no | Which `jellyfin_tv` path to use (default `0`). |

```bash
curl "http://localhost:8090/media/tv/files?title=Breaking%20Bad%20(2008)"
```

Response:
```json
["/mnt/hdd0/jellyfin/tv/Breaking Bad (2008)/Season 1/Breaking Bad (2008) - S01E01.mkv", "/mnt/hdd0/jellyfin/tv/Breaking Bad (2008)/Season 1/Breaking Bad (2008) - S01E02.mkv"]
```

---

### `GET /media/movies/files`

Lists all files recursively under an existing movie folder in the selected **movies** Jellyfin library.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `title` | yes | Exact movie folder name (a direct child of the selected library path). |
| `lib-index` | no | Which `jellyfin_movies` path to use (default `0`). |

```bash
curl "http://localhost:8090/media/movies/files?title=Inception%20(2010)"
```

Response:
```json
["/mnt/hdd0/jellyfin/movies/Inception (2010)/Inception (2010).mkv", "/mnt/hdd0/jellyfin/movies/Inception (2010)/Inception (2010).en.srt"]
```

---

### `GET /media/tv/file`

Fetches one file from the selected **TV** Jellyfin library for inspection. The `path` value should be an absolute path returned by `GET /media/tv/files` and must refer to a file under the selected `jellyfin_tv` root.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `path` | yes | Absolute file path under the selected TV library. |
| `lib-index` | no | Which `jellyfin_tv` path to use (default `0`). |

The response body is the raw file contents.

```bash
curl "http://localhost:8090/media/tv/file?path=%2Fmnt%2Fhdd0%2Fjellyfin%2Ftv%2FBreaking%20Bad%20(2008)%2FSeason%201%2FBreaking%20Bad%20(2008)%20-%20S01E01.mkv" \
  -o episode-1.mkv
```

---

### `GET /media/movies/file`

Fetches one file from the selected **movies** Jellyfin library for inspection. The `path` value should be an absolute path returned by `GET /media/movies/files` and must refer to a file under the selected `jellyfin_movies` root.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `path` | yes | Absolute file path under the selected movies library. |
| `lib-index` | no | Which `jellyfin_movies` path to use (default `0`). |

The response body is the raw file contents.

```bash
curl "http://localhost:8090/media/movies/file?path=%2Fmnt%2Fhdd0%2Fjellyfin%2Fmovies%2FInception%20(2010)%2FInception%20(2010).mkv" \
  -o Inception.mkv
```

---

### `GET /media/tv/ffprobe`

Returns `ffprobe` metadata for one file under the selected **TV** Jellyfin library as JSON. The `path` value should be an absolute path returned by `GET /media/tv/files`.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `path` | yes | Absolute file path under the selected TV library. |
| `lib-index` | no | Which `jellyfin_tv` path to use (default `0`). |

```bash
curl "http://localhost:8090/media/tv/ffprobe?path=%2Fmnt%2Fhdd0%2Fjellyfin%2Ftv%2FBreaking%20Bad%20(2008)%2FSeason%201%2FBreaking%20Bad%20(2008)%20-%20S01E01.mkv"
```

---

### `GET /media/movies/ffprobe`

Returns `ffprobe` metadata for one file under the selected **movies** Jellyfin library as JSON. The `path` value should be an absolute path returned by `GET /media/movies/files`.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `path` | yes | Absolute file path under the selected movies library. |
| `lib-index` | no | Which `jellyfin_movies` path to use (default `0`). |

```bash
curl "http://localhost:8090/media/movies/ffprobe?path=%2Fmnt%2Fhdd0%2Fjellyfin%2Fmovies%2FInception%20(2010)%2FInception%20(2010).mkv"
```

---

### `GET /media/tv/audio`

Extracts one audio stream from a video file under the selected **TV** Jellyfin library. It uses the same `path`, `type`, `stream`, and raw-only `ext` parameters as `GET /source/audio`; `path` must be under the selected `jellyfin_tv` root.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `path` | yes | Absolute video file path under the selected TV library. |
| `type` | yes | `raw` or `wav`. |
| `stream` | yes | ffmpeg stream map, such as `0:1` or `0:a:1`. |
| `ext` | raw only | Output extension: `aac`, `ac3`, or `m4a`. |
| `lib-index` | no | Which `jellyfin_tv` path to use (default `0`). |

The extracted audio is streamed directly to the response.

The exact ffmpeg commands used are listed in [Audio Extraction Commands](#audio-extraction-commands).

---

### `GET /media/movies/audio`

Extracts one audio stream from a video file under the selected **movies** Jellyfin library. It uses the same `path`, `type`, `stream`, and raw-only `ext` parameters as `GET /source/audio`; `path` must be under the selected `jellyfin_movies` root.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `path` | yes | Absolute video file path under the selected movies library. |
| `type` | yes | `raw` or `wav`. |
| `stream` | yes | ffmpeg stream map, such as `0:1` or `0:a:1`. |
| `ext` | raw only | Output extension: `aac`, `ac3`, or `m4a`. |
| `lib-index` | no | Which `jellyfin_movies` path to use (default `0`). |

The extracted audio is streamed directly to the response.

The exact ffmpeg commands used are listed in [Audio Extraction Commands](#audio-extraction-commands).

---

### `GET /media/tv/clip` and `GET /media/movies/clip`

Creates a downloadable MP4 clip from a video in the selected TV or movies library. The source and any sidecar subtitle path must be absolute paths inside that same library. Symlinks are resolved before the paths are checked.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `path` | yes | Absolute source video path under the selected library. |
| `start` | yes | Non-negative start time in seconds or `HH:MM:SS[.mmm]` format. |
| `duration` | yes | Positive duration in seconds or timestamp format, up to 5 minutes. |
| `audio-stream` | no | Absolute audio stream index from ffprobe. Defaults to the first audio stream. |
| `subtitle-stream` | no | Absolute embedded subtitle stream index from ffprobe. The subtitle is burned into the clip. |
| `subtitle-path` | no | Absolute sidecar subtitle path under the selected library. Mutually exclusive with `subtitle-stream`. |
| `lib-index` | no | Which library path to use (default `0`). |

Without subtitles, ffmpeg copies the video stream. The requested start is therefore constrained by source keyframes and may not be frame-exact. AAC audio is copied; other selected audio codecs are converted to AAC for MP4 compatibility.

Burning subtitles requires video encoding. In that mode only the requested segment is encoded to H.264 and its audio is encoded to AAC to keep the accurately cut video and audio aligned; ffmpeg seeks before reading the input rather than decoding the full movie first.

The server finishes a conventional MP4 in `${TMPDIR:-/tmp}/jellybrarian-clips` before sending the response. It removes the file after the transfer or a failed request, removes partial output after ffmpeg errors, and cleans stale `clip-*.mp4` files at startup. A full temporary filesystem or exhausted disk quota returns **507 Insufficient Storage** without beginning the download. When overriding `TMPDIR` in Docker, the mounted directory must be owned by container UID `1000`.

```bash
curl -G "http://localhost:8090/media/movies/clip" \
  --data-urlencode "path=/mnt/hdd0/jellyfin/movies/Inception (2010)/Inception (2010).mkv" \
  --data-urlencode "start=01:12:30.500" \
  --data-urlencode "duration=30" \
  --data-urlencode "audio-stream=2" \
  --data-urlencode "subtitle-stream=4" \
  -o inception-clip.mp4

curl -G "http://localhost:8090/media/tv/clip" \
  --data-urlencode "path=/mnt/hdd0/jellyfin/tv/Example/Season 1/Example - S01E01.mkv" \
  --data-urlencode "start=00:15:00" \
  --data-urlencode "duration=45" \
  -o episode-clip.mp4
```

Timestamp values containing colons require the full `HH:MM:SS` form.

---

### `GET /media/music/artists`

Lists artist folder names in the selected **music** Jellyfin library, sorted alphabetically.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `q` | no | Filter by space-separated keywords, case- and accent-insensitive. All keywords must appear in the artist name. |
| `limit` | no | If `> 0` and `q` is not set, return only the most recently modified artists. When `q` is set, `limit` is ignored. |
| `lib-index` | no | Which `jellyfin_music` path to use (default `0`). |

```bash
curl "http://localhost:8090/media/music/artists?q=radio"
```

```json
["Radiohead"]
```

---

### `GET /media/music/albums`

Lists album folder names directly under an artist in the selected **music** Jellyfin library, sorted alphabetically.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `artist` | yes | Exact artist folder name, as returned by `GET /media/music/artists`. |
| `lib-index` | no | Which `jellyfin_music` path to use (default `0`). |

```bash
curl "http://localhost:8090/media/music/albums?artist=Radiohead"
```

```json
["Kid A", "OK Computer"]
```

---

### `GET /media/music/files`

Lists all files recursively under one album in the selected **music** Jellyfin library. This includes audio, artwork, and sidecar lyric files such as `.lrc`.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `artist` | yes | Exact artist folder name. |
| `album` | yes | Exact album folder name directly under the artist. |
| `lib-index` | no | Which `jellyfin_music` path to use (default `0`). |

```bash
curl -G "http://localhost:8090/media/music/files" \
  --data-urlencode "artist=Metallica" \
  --data-urlencode "album=Master of Puppets"
```

Response:

```json
[
  "/mnt/hdd0/jellyfin/music/Metallica/Master of Puppets/01 - Battery.flac",
  "/mnt/hdd0/jellyfin/music/Metallica/Master of Puppets/01 - Battery.lrc"
]
```

The artist and album must each be a single folder name; path traversal and nested values are rejected.

---

### `GET /media/music/file`

Fetches one file from the selected **music** Jellyfin library. The `path` value should be an absolute path returned by `GET /media/music/files` and must remain under the selected music library root.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `path` | yes | Absolute file path under the selected music library. |
| `lib-index` | no | Which `jellyfin_music` path to use (default `0`). |

The response body contains the raw file contents, allowing clients to retrieve `.lrc` lyrics, artwork, or audio files.

```bash
curl -G "http://localhost:8090/media/music/file" \
  --data-urlencode "path=/mnt/hdd0/jellyfin/music/Metallica/Master of Puppets/01 - Battery.lrc"
```

---

### `PUT /media/music/add`

Hard-links one source album into the selected **music** Jellyfin library. By default, every file under `source-path` is discovered and its relative directory layout is preserved.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `source-path` | yes | File or directory path under the source root. |
| `artist` | yes | Destination artist folder name. |
| `album` | yes | Destination album folder name. |
| `lib-index` | no | Which `jellyfin_music` path to use (default `0`). |

```bash
curl -X PUT "http://localhost:8090/media/music/add?source-path=Metallica%20-%20Master%20of%20Puppets&artist=Metallica&album=Master%20of%20Puppets"
```

An optional request body can provide a `files` map instead of automatic discovery. Source paths are relative to `source-path`; destination paths are relative to the destination album. This can add one `.lrc` file without relinking the rest of the album:

```json
{
  "files": {
    "01 - Battery.lrc": "01 - Battery.lrc"
  }
}
```

```bash
curl -X PUT "http://localhost:8090/media/music/add?source-path=Metallica%20-%20Master%20of%20Puppets&artist=Metallica&album=Master%20of%20Puppets" \
  --data-binary '{"files":{"01 - Battery.lrc":"01 - Battery.lrc"}}'
```

Response:

```json
{
  "source_path": "Metallica - Master of Puppets",
  "artist": "Metallica",
  "album": "Master of Puppets",
  "linked": [
    "/mnt/hdd0/jellyfin/music/Metallica/Master of Puppets/01 - Battery.flac",
    "/mnt/hdd0/jellyfin/music/Metallica/Master of Puppets/01 - Battery.lrc"
  ]
}
```

---

### `PUT /media/artists/{artist}/organize`

Scans the source directory for folders matching `<artist> - <album>` and hard-links
their contents into the selected **music** Jellyfin library path.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `lib-index` | no   | Which `jellyfin_music` path to use (default `0`). |

```bash
curl -X PUT http://localhost:8090/media/artists/Metallica/organize
curl -X PUT "http://localhost:8090/media/artists/Metallica/organize?lib-index=1"
```

**Single-disc album** (directory contains files):
```
source/Metallica - Master of Puppets/  →  jellyfin/music/Metallica/Master of Puppets/
```

**Multi-disc album** (directory contains subdirectories):
The disc number is parsed from the subdirectory name (any integer found in the name).
```
source/Metallica - S&M/
  CD 1/   →  jellyfin/music/Metallica/S&M/Disc 1/
  CD 2/   →  jellyfin/music/Metallica/S&M/Disc 2/
```

Response:
```json
{
  "artist": "Metallica",
  "linked": [
    "/mnt/hdd0/jellyfin/music/Metallica/Master of Puppets/01 - Battery.flac",
    "/mnt/hdd0/jellyfin/music/Metallica/Master of Puppets/02 - Master of Puppets.flac"
  ]
}
```

If a destination file already exists, it is removed and replaced by the new hard link.

All files are linked without extension filtering. To add external lyrics, upload an `.lrc` file with the same basename as its audio file into the source album using `PUT /source/file`, then rerun this endpoint:

```text
01 - Battery.flac
01 - Battery.lrc
```

---

### `PUT /media/artists/{artist}/delist`

Removes the selected artist folder from the music Jellyfin library. Files under the
source directory are not deleted.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `lib-index` | no   | Which `jellyfin_music` path to use (default `0`). |

```bash
curl -X PUT -H "X-Jellybrarian-Token: $JELLYBRARIAN_AUTH_TOKEN" http://localhost:8090/media/artists/Radiohead/delist
```

Response:
```json
{
  "artist": "Radiohead"
}
```

If the artist folder is already absent, the request succeeds.

---

### `PUT /media/tv/add`

Finds video files at the given path (file or directory under the source root), parses
season/episode from filenames, and hard-links them into the selected **TV** Jellyfin library as
`{title}/Season N/{title} - S01E01.ext`.

**Query parameters:**

| Parameter   | Required | Description                                      |
|------------|----------|--------------------------------------------------|
| `source-path` | yes     | Path under source dir (e.g. `Breaking Bad` or `Show/Season 1`) |
| `title`      | yes     | Jellyfin show title (e.g. `Breaking Bad (2008)`) |
| `lib-index` | no   | Which `jellyfin_tv` path to use (default `0`). |

The optional request body can provide an explicit JSON `files` map instead of automatic video discovery:

```json
{
  "files": {
    "episode-1.mkv": "Season 1/Breaking Bad (2008) - S01E01.mkv",
    "episode-2.mkv": "Season 1/Breaking Bad (2008) - S01E02.mkv"
  }
}
```

When provided, each source path is relative to `source-path` and each destination path is relative to the TV library folder named by `title`. Paths may not escape those directories. If omitted or empty, video files are discovered automatically and filenames are parsed for season/episode information.

```bash
curl -X PUT "http://localhost:8090/media/tv/add?source-path=Breaking%20Bad&title=Breaking%20Bad%20(2008)"
curl -X PUT "http://localhost:8090/media/tv/add?source-path=Breaking%20Bad&title=Breaking%20Bad%20(2008)&lib-index=1"
```

Response:
```json
{
  "source_path": "Breaking Bad",
  "title": "Breaking Bad (2008)",
  "linked": ["/mnt/hdd0/jellyfin/tv/Breaking Bad (2008)/Season 1/Breaking Bad (2008) - S01E01.mkv", "..."]
}
```

Files that cannot be parsed for season/episode are skipped. Existing destination files are replaced when linking.

---

### `PUT /media/movies/add`

Finds video file(s) at the given path (single file or directory under the source root)
and hard-links them into the selected **movies** Jellyfin library.

- **Single file:** `{title}/{title}.ext`
- **Multiple files:** `{title}/{title}-part-1.ext`, `{title}-part-2.ext`, ...

**Query parameters:**

| Parameter   | Required | Description                                      |
|------------|----------|--------------------------------------------------|
| `source-path` | yes     | Path under source dir (file or directory, e.g. `Inception.2010.mkv` or `Lord of the Rings`) |
| `title`      | yes     | Jellyfin movie title (e.g. `Inception (2010)`)   |
| `lib-index` | no   | Which `jellyfin_movies` path to use (default `0`). |

The optional request body can provide an explicit JSON `files` map instead of automatic file discovery:

```json
{
  "files": {
    "movie.mkv": "Inception (2010).mkv",
    "audio.es.aac": "Inception (2010).es.aac"
  }
}
```

When provided, each source path is relative to `source-path` and each destination path is relative to the movie library folder named by `title`. Paths may not escape those directories. If omitted or empty, video files and supported audio/subtitle tracks are discovered automatically.

When the map is provided, video discovery is skipped and only the mapped files are linked. This allows a subtitle to be added to an existing movie without including a video in the request:

```json
{
  "files": {
    "subtitle.srt": "Inception (2010).en.srt"
  }
}
```

```bash
curl -X PUT "http://localhost:8090/media/movies/add?source-path=Inception.2010.mkv&title=Inception%20(2010)"
```

Response:
```json
{
  "source_path": "Inception.2010.mkv",
  "title": "Inception (2010)",
  "linked": ["/mnt/hdd0/jellyfin/movies/Inception (2010)/Inception (2010).mkv"]
}
```

Existing destination files are replaced when linking.

---

### `PUT /media/tv/delist`

Removes the TV show folder `{title}` under the selected **TV** Jellyfin library (everything Jellyfin had for that show: hard links, season folders, etc.). Files under the **source** directory are **not** deleted.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `title`   | yes      | Exact show folder name (as listed by `GET /media/tv/titles`). |
| `lib-index` | no   | Which `jellyfin_tv` path to use (default `0`). |

If that folder is already absent, the request still succeeds (idempotent).

```bash
curl -X PUT "http://localhost:8090/media/tv/delist?title=Breaking%20Bad%20(2008)"
```

Response:
```json
{ "title": "Breaking Bad (2008)" }
```

**400** if `title` cannot be resolved to a direct child folder of the library (e.g. path-like values).

---

### `PUT /media/movies/delist`

Removes the movie folder `{title}` under the selected **movies** Jellyfin library. Same behavior as TV delist: only the library tree is removed; **source** files stay on disk.

**Query parameters:**

| Parameter | Required | Description |
|-----------|----------|-------------|
| `title`   | yes      | Exact movie folder name (as listed by `GET /media/movies/titles`). |
| `lib-index` | no   | Which `jellyfin_movies` path to use (default `0`). |

If the folder is already gone, the request succeeds.

```bash
curl -X PUT "http://localhost:8090/media/movies/delist?title=Inception%20(2010)"
```

Response:
```json
{ "title": "Inception (2010)" }
```

**400** if `title` is not a valid single folder name under the library.

---

## Audio Extraction Commands

The audio endpoints execute ffmpeg directly, without a shell. `$path` is the validated absolute input path and `$stream` is the requested stream map. Output is always written to stdout through `pipe:1`; `out` is not a request parameter and no output file is created on the server.

For `type=raw&ext=aac`:
```text
ffmpeg -nostdin -v error -i "$path" -map "$stream" -c:a copy -f adts pipe:1
```

For `type=raw&ext=ac3`:
```text
ffmpeg -nostdin -v error -i "$path" -map "$stream" -c:a copy -f ac3 pipe:1
```

For `type=raw&ext=m4a`:
```text
ffmpeg -nostdin -v error -i "$path" -map "$stream" -c:a copy -f mp4 -movflags frag_keyframe+empty_moov+default_base_moof -avoid_negative_ts make_zero pipe:1
```

The fragmented MP4 flags are required because stdout is not seekable.

For `type=wav`:
```text
ffmpeg -nostdin -v error -i "$path" -map "$stream" -ac 1 -ar 22050 -f wav pipe:1
```

These commands are identical for `GET /source/audio`, `GET /media/tv/audio`, and `GET /media/movies/audio`; only the validated root for `$path` differs.

---

## Deploy with Docker

Edit `config.toml` with your actual paths and create `.env` from `.env.example`,
then on the Pi:

```bash
git clone <repo> && cd jellybrarian
docker build -t jellybrarian .
docker run -d \
  --name jellybrarian \
  --restart unless-stopped \
  --user 1000 \
  --env-file .env \
  -p 8296:8090 \
  -v "$(pwd)/config.toml:/app/config.toml:ro" \
  -v /mnt/hdd0:/mnt/hdd0 \
  jellybrarian
```

All paths in `config.toml` should be absolute paths as they appear on the host
(e.g. `/mnt/hdd0/source`). The service is accessible at `http://raspberry.local:8296`.

> **Note:** Hard links require source and destination to be on the same filesystem.
> As long as everything under `/mnt/hdd0` is one volume, this works fine inside
> the container since the whole mount is shared.

## Project Structure

```
jellybrarian/
├── main.go              # entry point, CLI flags, starts server
├── config/
│   └── config.go        # TOML loading and validation
├── media/
│   ├── media.go         # MediaManager: listing and hard-link organization
│   └── media_test.go    # tests
├── ffmpeg/
│   └── ffmpeg.go        # ffmpeg and ffprobe subprocess operations
├── server/
│   ├── server.go        # HTTP route definitions
│   ├── library.go       # LibraryKind, createMediaManager, lib-index resolution
│   └── input.go         # query parameter helpers
├── Dockerfile
├── .env.example
└── config.toml
```
