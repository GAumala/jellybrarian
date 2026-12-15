package server

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"jellybrarian/config"
	"jellybrarian/media"
)

func New(cfg *config.Config) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /source/list", func(w http.ResponseWriter, r *http.Request) {
		limit, err := queryInt(r, "limit", 0)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mgr := mediaManager(cfg, "")
		q := r.URL.Query().Get("q")

		names, err := mgr.ListSource(q, limit)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(names)
	})

	mux.HandleFunc("GET /source/files", func(w http.ResponseWriter, r *http.Request) {
		title := r.URL.Query().Get("title")
		if title == "" {
			http.Error(w, "title query parameter is required", http.StatusBadRequest)
			return
		}
		mgr := mediaManager(cfg, "")

		files, err := mgr.ListSourceFiles(title)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(files)
	})

	mux.HandleFunc("GET /source/file", func(w http.ResponseWriter, r *http.Request) {
		serveScopedFile(w, r, cfg.Source)
	})

	mux.HandleFunc("PUT /source/file", func(w http.ResponseWriter, r *http.Request) {
		uploadScopedFile(w, r, cfg.Source)
	})

	mux.HandleFunc("DELETE /source/file", func(w http.ResponseWriter, r *http.Request) {
		deleteScopedFile(w, r, cfg.Source)
	})

	mux.HandleFunc("GET /source/ffprobe", func(w http.ResponseWriter, r *http.Request) {
		serveFFProbe(w, r, cfg.Source)
	})

	mux.HandleFunc("GET /source/audio", func(w http.ResponseWriter, r *http.Request) {
		serveAudio(w, r, cfg.Source)
	})

	mux.HandleFunc("GET /media/tv/titles", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryTV)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		q := r.URL.Query().Get("q")
		limit, err := queryInt(r, "limit", 0)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		names, err := mgr.ListLibraryTitles(q, limit)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(names)
	})

	mux.HandleFunc("GET /media/music/artists", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryMusic)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		limit, err := queryInt(r, "limit", 0)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		artists, err := mgr.ListLibraryTitles(r.URL.Query().Get("q"), limit)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(artists)
	})

	mux.HandleFunc("GET /media/music/albums", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryMusic)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		artist := r.URL.Query().Get("artist")
		if artist == "" {
			http.Error(w, "artist query parameter is required", http.StatusBadRequest)
			return
		}
		albums, err := mgr.ListArtistAlbums(artist)
		if err != nil {
			if errors.Is(err, media.ErrInvalidLibraryTitle) {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(albums)
	})

	mux.HandleFunc("GET /media/music/files", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryMusic)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		artist := r.URL.Query().Get("artist")
		album := r.URL.Query().Get("album")
		if artist == "" {
			http.Error(w, "artist query parameter is required", http.StatusBadRequest)
			return
		}
		if album == "" {
			http.Error(w, "album query parameter is required", http.StatusBadRequest)
			return
		}

		files, err := mgr.ListAlbumFiles(artist, album)
		if err != nil {
			if errors.Is(err, media.ErrInvalidLibraryTitle) {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(files)
	})

	mux.HandleFunc("GET /media/music/file", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryMusic)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		serveScopedFile(w, r, mgr.LibraryDir)
	})

	mux.HandleFunc("PUT /media/music/add", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryMusic)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		sourcePath := r.URL.Query().Get("source-path")
		artist := r.URL.Query().Get("artist")
		album := r.URL.Query().Get("album")
		if sourcePath == "" {
			http.Error(w, "source-path query parameter is required", http.StatusBadRequest)
			return
		}
		if artist == "" {
			http.Error(w, "artist query parameter is required", http.StatusBadRequest)
			return
		}
		if album == "" {
			http.Error(w, "album query parameter is required", http.StatusBadRequest)
			return
		}

		files := parseFilesBody(r)
		linked, err := mgr.AddMusicAlbum(sourcePath, artist, album, files)
		if err != nil {
			if errors.Is(err, media.ErrInvalidLibraryTitle) {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"source_path": sourcePath,
			"artist":      artist,
			"album":       album,
			"linked":      linked,
		})
	})

	mux.HandleFunc("GET /media/movies/titles", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryMovies)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		q := r.URL.Query().Get("q")
		limit, err := queryInt(r, "limit", 0)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		names, err := mgr.ListLibraryTitles(q, limit)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(names)
	})

	mux.HandleFunc("GET /media/movies/files", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryMovies)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		title := r.URL.Query().Get("title")
		if title == "" {
			http.Error(w, "title query parameter is required", http.StatusBadRequest)
			return
		}

		files, err := mgr.ListTitleFiles(title)
		if err != nil {
			if errors.Is(err, media.ErrInvalidLibraryTitle) {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(files)
	})

	mux.HandleFunc("GET /media/movies/file", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryMovies)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		serveScopedFile(w, r, mgr.LibraryDir)
	})

	mux.HandleFunc("GET /media/movies/ffprobe", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryMovies)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		serveFFProbe(w, r, mgr.LibraryDir)
	})

	mux.HandleFunc("GET /media/movies/audio", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryMovies)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		serveAudio(w, r, mgr.LibraryDir)
	})

	mux.HandleFunc("GET /media/movies/clip", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryMovies)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		serveClip(w, r, mgr.LibraryDir)
	})

	mux.HandleFunc("GET /media/tv/files", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryTV)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		title := r.URL.Query().Get("title")
		if title == "" {
			http.Error(w, "title query parameter is required", http.StatusBadRequest)
			return
		}

		files, err := mgr.ListTitleFiles(title)
		if err != nil {
			if errors.Is(err, media.ErrInvalidLibraryTitle) {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(files)
	})

	mux.HandleFunc("GET /media/tv/file", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryTV)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		serveScopedFile(w, r, mgr.LibraryDir)
	})

	mux.HandleFunc("GET /media/tv/ffprobe", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryTV)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		serveFFProbe(w, r, mgr.LibraryDir)
	})

	mux.HandleFunc("GET /media/tv/audio", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryTV)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		serveAudio(w, r, mgr.LibraryDir)
	})

	mux.HandleFunc("GET /media/tv/clip", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryTV)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		serveClip(w, r, mgr.LibraryDir)
	})

	mux.HandleFunc("PUT /media/artists/{artist}/organize", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryMusic)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		artist := r.PathValue("artist")
		if artist == "" {
			http.Error(w, "artist is required", http.StatusBadRequest)
			return
		}

		linked, err := mgr.OrganizeArtist(artist)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"artist": artist,
			"linked": linked,
		})
	})

	mux.HandleFunc("PUT /media/artists/{artist}/delist", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryMusic)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		artist := r.PathValue("artist")
		if artist == "" {
			http.Error(w, "artist is required", http.StatusBadRequest)
			return
		}

		if err := mgr.DelistArtist(artist); err != nil {
			if errors.Is(err, media.ErrInvalidLibraryTitle) {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"artist": artist,
		})
	})

	mux.HandleFunc("PUT /media/tv/add", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryTV)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		sourcePath := r.URL.Query().Get("source-path")
		title := r.URL.Query().Get("title")

		if sourcePath == "" {
			http.Error(w, "source-path query parameter is required", http.StatusBadRequest)
			return
		}
		if title == "" {
			http.Error(w, "title query parameter is required", http.StatusBadRequest)
			return
		}

		files := parseFilesBody(r)

		linked, err := mgr.AddTVSeason(sourcePath, title, files)
		if err != nil {
			var nv *media.ErrNoVideoFiles
			if errors.As(err, &nv) {
				writeErrNoVideoFiles(w, nv)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"source_path": sourcePath,
			"title":       title,
			"linked":      linked,
		})
	})

	mux.HandleFunc("PUT /media/movies/add", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryMovies)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		sourcePath := r.URL.Query().Get("source-path")
		title := r.URL.Query().Get("title")

		if sourcePath == "" {
			http.Error(w, "source-path query parameter is required", http.StatusBadRequest)
			return
		}
		if title == "" {
			http.Error(w, "title query parameter is required", http.StatusBadRequest)
			return
		}

		files := parseFilesBody(r)

		linked, err := mgr.AddMovie(sourcePath, title, files)
		if err != nil {
			var nv *media.ErrNoVideoFiles
			if errors.As(err, &nv) {
				writeErrNoVideoFiles(w, nv)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"source_path": sourcePath,
			"title":       title,
			"linked":      linked,
		})
	})

	mux.HandleFunc("PUT /media/tv/delist", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryTV)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		title := r.URL.Query().Get("title")
		if title == "" {
			http.Error(w, "title query parameter is required", http.StatusBadRequest)
			return
		}

		if err := mgr.DelistTitle(title); err != nil {
			if errors.Is(err, media.ErrInvalidLibraryTitle) {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"title": title,
		})
	})

	mux.HandleFunc("PUT /media/movies/delist", func(w http.ResponseWriter, r *http.Request) {
		mgr, err := createMediaManager(r, cfg, LibraryMovies)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		title := r.URL.Query().Get("title")
		if title == "" {
			http.Error(w, "title query parameter is required", http.StatusBadRequest)
			return
		}

		if err := mgr.DelistTitle(title); err != nil {
			if errors.Is(err, media.ErrInvalidLibraryTitle) {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"title": title,
		})
	})

	return authenticate(cfg.AuthToken, mux)
}

func authenticate(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !validToken(r, token) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="jellybrarian"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func validToken(r *http.Request, expected string) bool {
	if expected == "" {
		return true
	}

	actual := r.Header.Get("X-Jellybrarian-Token")
	if actual == "" {
		auth := r.Header.Get("Authorization")
		if strings.HasPrefix(auth, "Bearer ") {
			actual = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		}
	}
	if actual == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(actual), []byte(expected)) == 1
}

func writeErrNoVideoFiles(w http.ResponseWriter, nv *media.ErrNoVideoFiles) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error":   nv.Error(),
		"src_dir": nv.SrcDir,
		"files":   nv.Files,
	})
}
