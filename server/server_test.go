package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"jellybrarian/config"
)

func TestAuthRequired(t *testing.T) {
	handler := New(testConfig(t))

	req := httptest.NewRequest(http.MethodGet, "/source/list", nil)
	resp := httptest.NewRecorder()

	handler.ServeHTTP(resp, req)

	if resp.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, resp.Code)
	}
}

func TestAuthWithTokenHeader(t *testing.T) {
	handler := New(testConfig(t))

	req := httptest.NewRequest(http.MethodGet, "/source/list", nil)
	req.Header.Set("X-Jellybrarian-Token", "test-secret")
	resp := httptest.NewRecorder()

	handler.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, resp.Code)
	}
}

func TestAuthWithBearerToken(t *testing.T) {
	handler := New(testConfig(t))

	req := httptest.NewRequest(http.MethodGet, "/source/list", nil)
	req.Header.Set("Authorization", "Bearer test-secret")
	resp := httptest.NewRecorder()

	handler.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, resp.Code)
	}
}

func TestAuthDisabledWithoutConfiguredToken(t *testing.T) {
	cfg := testConfig(t)
	cfg.AuthToken = ""
	handler := New(cfg)

	req := httptest.NewRequest(http.MethodGet, "/source/list", nil)
	resp := httptest.NewRecorder()

	handler.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, resp.Code)
	}
}

func TestListSourceQuery(t *testing.T) {
	cfg := testConfig(t)
	for _, name := range []string{"The Matrix", "Inception"} {
		if err := os.Mkdir(filepath.Join(cfg.Source, name), 0755); err != nil {
			t.Fatalf("failed to create source entry %q: %v", name, err)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/source/list?q=matrix", nil)
	req.Header.Set("X-Jellybrarian-Token", "test-secret")
	resp := httptest.NewRecorder()

	New(cfg).ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, resp.Code, resp.Body.String())
	}
	if got := resp.Body.String(); !strings.Contains(got, `"The Matrix"`) || strings.Contains(got, "Inception") {
		t.Fatalf("unexpected filtered response: %s", got)
	}
}

func TestDelistArtistEndpoint(t *testing.T) {
	cfg := testConfig(t)
	artistDir := filepath.Join(cfg.JellyfinMusic[0], "Radiohead")
	if err := os.MkdirAll(filepath.Join(artistDir, "Kid A"), 0755); err != nil {
		t.Fatalf("failed to create artist dir: %v", err)
	}
	handler := New(cfg)

	req := httptest.NewRequest(http.MethodPut, "/media/artists/Radiohead/delist", nil)
	req.Header.Set("X-Jellybrarian-Token", "test-secret")
	resp := httptest.NewRecorder()

	handler.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, resp.Code)
	}
	if _, err := os.Stat(artistDir); !os.IsNotExist(err) {
		t.Fatal("expected artist library folder removed")
	}
}

func TestListMusicAlbumFilesEndpoint(t *testing.T) {
	cfg := testConfig(t)
	albumDir := filepath.Join(cfg.JellyfinMusic[0], "Radiohead", "Kid A")
	if err := os.MkdirAll(albumDir, 0755); err != nil {
		t.Fatalf("failed to create album dir: %v", err)
	}
	for _, name := range []string{"01 - Everything in Its Right Place.flac", "01 - Everything in Its Right Place.lrc"} {
		if err := os.WriteFile(filepath.Join(albumDir, name), []byte(name), 0644); err != nil {
			t.Fatalf("failed to create album file: %v", err)
		}
	}

	values := url.Values{"artist": {"Radiohead"}, "album": {"Kid A"}}
	req := httptest.NewRequest(http.MethodGet, "/media/music/files?"+values.Encode(), nil)
	req.Header.Set("X-Jellybrarian-Token", "test-secret")
	resp := httptest.NewRecorder()

	New(cfg).ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, resp.Code, resp.Body.String())
	}
	if got := resp.Body.String(); !strings.Contains(got, ".flac") || !strings.Contains(got, ".lrc") {
		t.Fatalf("unexpected album files response: %s", got)
	}
}

func TestListMusicArtistsEndpoint(t *testing.T) {
	cfg := testConfig(t)
	for _, artist := range []string{"Radiohead", "Rosalía", "Metallica"} {
		if err := os.Mkdir(filepath.Join(cfg.JellyfinMusic[0], artist), 0755); err != nil {
			t.Fatalf("failed to create artist dir: %v", err)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/media/music/artists?q=rosalia", nil)
	req.Header.Set("X-Jellybrarian-Token", "test-secret")
	resp := httptest.NewRecorder()
	New(cfg).ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, resp.Code, resp.Body.String())
	}
	if got := resp.Body.String(); !strings.Contains(got, `"Rosalía"`) || strings.Contains(got, "Radiohead") {
		t.Fatalf("unexpected artist search response: %s", got)
	}
}

func TestListMusicAlbumsEndpoint(t *testing.T) {
	cfg := testConfig(t)
	artistDir := filepath.Join(cfg.JellyfinMusic[0], "Radiohead")
	for _, album := range []string{"OK Computer", "Kid A"} {
		if err := os.MkdirAll(filepath.Join(artistDir, album), 0755); err != nil {
			t.Fatalf("failed to create album dir: %v", err)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/media/music/albums?artist=Radiohead", nil)
	req.Header.Set("X-Jellybrarian-Token", "test-secret")
	resp := httptest.NewRecorder()
	New(cfg).ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, resp.Code, resp.Body.String())
	}
	if got := resp.Body.String(); got != "[\"Kid A\",\"OK Computer\"]\n" {
		t.Fatalf("unexpected albums response: %s", got)
	}
}

func TestAddMusicAlbumEndpoint(t *testing.T) {
	cfg := testConfig(t)
	sourceDir := filepath.Join(cfg.Source, "Radiohead - Kid A")
	if err := os.MkdirAll(sourceDir, 0755); err != nil {
		t.Fatalf("failed to create source dir: %v", err)
	}
	lyrics := filepath.Join(sourceDir, "01 - Everything in Its Right Place.lrc")
	if err := os.WriteFile(lyrics, []byte("[00:01.00]lyrics"), 0644); err != nil {
		t.Fatalf("failed to create lyrics: %v", err)
	}
	audio := filepath.Join(sourceDir, "01 - Everything in Its Right Place.flac")
	if err := os.WriteFile(audio, []byte("audio"), 0644); err != nil {
		t.Fatalf("failed to create audio: %v", err)
	}

	values := url.Values{
		"source-path": {"Radiohead - Kid A"},
		"artist":      {"Radiohead"},
		"album":       {"Kid A"},
	}
	req := httptest.NewRequest(http.MethodPut, "/media/music/add?"+values.Encode(), nil)
	req.Header.Set("X-Jellybrarian-Token", "test-secret")
	resp := httptest.NewRecorder()

	New(cfg).ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, resp.Code, resp.Body.String())
	}
	dst := filepath.Join(cfg.JellyfinMusic[0], "Radiohead", "Kid A", "01 - Everything in Its Right Place.lrc")
	srcInfo, err := os.Stat(lyrics)
	if err != nil {
		t.Fatalf("failed to stat lyrics source: %v", err)
	}
	dstInfo, err := os.Stat(dst)
	if err != nil {
		t.Fatalf("failed to stat lyrics destination: %v", err)
	}
	if !os.SameFile(srcInfo, dstInfo) {
		t.Fatal("expected lyrics source and destination to be hard links")
	}
	audioDst := filepath.Join(cfg.JellyfinMusic[0], "Radiohead", "Kid A", "01 - Everything in Its Right Place.flac")
	if _, err := os.Stat(audioDst); err != nil {
		t.Fatalf("expected discovered audio destination: %v", err)
	}
}

func TestServeScopedFile(t *testing.T) {
	cfg := testConfig(t)
	for _, dir := range []string{filepath.Join(filepath.Dir(cfg.Source), "movies"), filepath.Join(filepath.Dir(cfg.Source), "tv")} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatalf("failed to create library dir: %v", err)
		}
	}
	cfg.JellyfinMovies = []string{filepath.Join(filepath.Dir(cfg.Source), "movies")}
	cfg.JellyfinTV = []string{filepath.Join(filepath.Dir(cfg.Source), "tv")}

	tests := []struct {
		name  string
		route string
		root  string
	}{
		{name: "source", route: "/source/file", root: cfg.Source},
		{name: "music", route: "/media/music/file", root: cfg.JellyfinMusic[0]},
		{name: "movies", route: "/media/movies/file", root: cfg.JellyfinMovies[0]},
		{name: "tv", route: "/media/tv/file", root: cfg.JellyfinTV[0]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filename := "inspect.txt"
			if tt.name == "music" {
				filename = "lyrics.lrc"
			}
			path := filepath.Join(tt.root, filename)
			if err := os.WriteFile(path, []byte("inspect me"), 0644); err != nil {
				t.Fatalf("failed to write test file: %v", err)
			}
			req := httptest.NewRequest(http.MethodGet, tt.route+"?path="+url.QueryEscape(path), nil)
			req.Header.Set("X-Jellybrarian-Token", "test-secret")
			resp := httptest.NewRecorder()

			New(cfg).ServeHTTP(resp, req)

			if resp.Code != http.StatusOK {
				t.Fatalf("expected status %d, got %d: %s", http.StatusOK, resp.Code, resp.Body.String())
			}
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatalf("failed to read response: %v", err)
			}
			if string(body) != "inspect me" {
				t.Fatalf("expected file contents, got %q", body)
			}
		})
	}
}

func TestServeScopedFileRejectsOutsidePath(t *testing.T) {
	cfg := testConfig(t)
	outside := filepath.Join(filepath.Dir(cfg.Source), "outside.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0644); err != nil {
		t.Fatalf("failed to write outside file: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/source/file?path="+url.QueryEscape(outside), nil)
	req.Header.Set("X-Jellybrarian-Token", "test-secret")
	resp := httptest.NewRecorder()

	New(cfg).ServeHTTP(resp, req)

	if resp.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, resp.Code)
	}
	if strings.Contains(resp.Body.String(), "secret") {
		t.Fatal("outside file contents were served")
	}
}

func TestUploadScopedFile(t *testing.T) {
	cfg := testConfig(t)
	targetDir := filepath.Join(cfg.Source, "uploads")
	if err := os.Mkdir(targetDir, 0755); err != nil {
		t.Fatalf("failed to create upload directory: %v", err)
	}
	target := filepath.Join(targetDir, "movie.mkv")
	req := httptest.NewRequest(http.MethodPut, "/source/file?path="+url.QueryEscape(target), strings.NewReader("video data"))
	req.Header.Set("X-Jellybrarian-Token", "test-secret")
	resp := httptest.NewRecorder()

	New(cfg).ServeHTTP(resp, req)

	if resp.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, resp.Code, resp.Body.String())
	}
	contents, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("failed to read uploaded file: %v", err)
	}
	if string(contents) != "video data" {
		t.Fatalf("expected uploaded contents, got %q", contents)
	}
}

func TestUploadScopedFileRejectsOutsidePath(t *testing.T) {
	cfg := testConfig(t)
	target := filepath.Join(filepath.Dir(cfg.Source), "outside.mkv")
	req := httptest.NewRequest(http.MethodPut, "/source/file?path="+url.QueryEscape(target), strings.NewReader("video data"))
	req.Header.Set("X-Jellybrarian-Token", "test-secret")
	resp := httptest.NewRecorder()

	New(cfg).ServeHTTP(resp, req)

	if resp.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, resp.Code, resp.Body.String())
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("expected outside target not to be created")
	}
}

func TestUploadScopedFileDoesNotOverwrite(t *testing.T) {
	cfg := testConfig(t)
	target := filepath.Join(cfg.Source, "existing.mkv")
	if err := os.WriteFile(target, []byte("original"), 0644); err != nil {
		t.Fatalf("failed to create existing file: %v", err)
	}
	req := httptest.NewRequest(http.MethodPut, "/source/file?path="+url.QueryEscape(target), strings.NewReader("replacement"))
	req.Header.Set("X-Jellybrarian-Token", "test-secret")
	resp := httptest.NewRecorder()

	New(cfg).ServeHTTP(resp, req)

	if resp.Code != http.StatusConflict {
		t.Fatalf("expected status %d, got %d: %s", http.StatusConflict, resp.Code, resp.Body.String())
	}
	contents, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("failed to read existing file: %v", err)
	}
	if string(contents) != "original" {
		t.Fatalf("existing file was overwritten with %q", contents)
	}
}

func TestUploadScopedFileRejectsSymlinkOutsidePath(t *testing.T) {
	cfg := testConfig(t)
	outside := t.TempDir()
	link := filepath.Join(cfg.Source, "outside-link")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatalf("failed to create symlink: %v", err)
	}
	target := filepath.Join(link, "escaped.mkv")
	req := httptest.NewRequest(http.MethodPut, "/source/file?path="+url.QueryEscape(target), strings.NewReader("video data"))
	req.Header.Set("X-Jellybrarian-Token", "test-secret")
	resp := httptest.NewRecorder()

	New(cfg).ServeHTTP(resp, req)

	if resp.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, resp.Code, resp.Body.String())
	}
	if _, err := os.Stat(filepath.Join(outside, "escaped.mkv")); !os.IsNotExist(err) {
		t.Fatal("expected symlinked outside target not to be created")
	}
}

func TestDeleteScopedFile(t *testing.T) {
	cfg := testConfig(t)
	target := filepath.Join(cfg.Source, "delete-me.mkv")
	if err := os.WriteFile(target, []byte("video data"), 0644); err != nil {
		t.Fatalf("failed to create file: %v", err)
	}
	req := httptest.NewRequest(http.MethodDelete, "/source/file?path="+url.QueryEscape(target), nil)
	req.Header.Set("X-Jellybrarian-Token", "test-secret")
	resp := httptest.NewRecorder()

	New(cfg).ServeHTTP(resp, req)

	if resp.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d: %s", http.StatusNoContent, resp.Code, resp.Body.String())
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("expected file to be deleted")
	}
}

func TestDeleteScopedFileRejectsOutsidePath(t *testing.T) {
	cfg := testConfig(t)
	target := filepath.Join(filepath.Dir(cfg.Source), "outside.mkv")
	if err := os.WriteFile(target, []byte("secret"), 0644); err != nil {
		t.Fatalf("failed to create outside file: %v", err)
	}
	req := httptest.NewRequest(http.MethodDelete, "/source/file?path="+url.QueryEscape(target), nil)
	req.Header.Set("X-Jellybrarian-Token", "test-secret")
	resp := httptest.NewRecorder()

	New(cfg).ServeHTTP(resp, req)

	if resp.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, resp.Code, resp.Body.String())
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("expected outside file to remain: %v", err)
	}
}

func TestDeleteScopedFileNotFound(t *testing.T) {
	cfg := testConfig(t)
	target := filepath.Join(cfg.Source, "missing.mkv")
	req := httptest.NewRequest(http.MethodDelete, "/source/file?path="+url.QueryEscape(target), nil)
	req.Header.Set("X-Jellybrarian-Token", "test-secret")
	resp := httptest.NewRecorder()

	New(cfg).ServeHTTP(resp, req)

	if resp.Code != http.StatusNotFound {
		t.Fatalf("expected status %d, got %d: %s", http.StatusNotFound, resp.Code, resp.Body.String())
	}
}

func TestDeleteScopedFileRejectsDirectory(t *testing.T) {
	cfg := testConfig(t)
	target := filepath.Join(cfg.Source, "directory")
	if err := os.Mkdir(target, 0755); err != nil {
		t.Fatalf("failed to create directory: %v", err)
	}
	req := httptest.NewRequest(http.MethodDelete, "/source/file?path="+url.QueryEscape(target), nil)
	req.Header.Set("X-Jellybrarian-Token", "test-secret")
	resp := httptest.NewRecorder()

	New(cfg).ServeHTTP(resp, req)

	if resp.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d: %s", http.StatusBadRequest, resp.Code, resp.Body.String())
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("expected directory to remain: %v", err)
	}
}

func TestServeFFProbe(t *testing.T) {
	cfg := testConfig(t)
	path := filepath.Join(cfg.Source, "inspect.mkv")
	if err := os.WriteFile(path, []byte("not a real media file"), 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	binDir := t.TempDir()
	ffprobe := filepath.Join(binDir, "ffprobe")
	script := "#!/bin/sh\nprintf '%s' '{\"streams\":[],\"format\":{\"filename\":\"inspect.mkv\"}}'\n"
	if err := os.WriteFile(ffprobe, []byte(script), 0755); err != nil {
		t.Fatalf("failed to write fake ffprobe: %v", err)
	}
	t.Setenv("PATH", binDir)

	req := httptest.NewRequest(http.MethodGet, "/source/ffprobe?path="+url.QueryEscape(path), nil)
	req.Header.Set("X-Jellybrarian-Token", "test-secret")
	resp := httptest.NewRecorder()

	New(cfg).ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, resp.Code, resp.Body.String())
	}
	if got := resp.Body.String(); got != "{\"streams\":[],\"format\":{\"filename\":\"inspect.mkv\"}}" {
		t.Fatalf("unexpected ffprobe output: %q", got)
	}
}

func TestServeAudio(t *testing.T) {
	cfg := testConfig(t)
	path := filepath.Join(cfg.Source, "inspect.mkv")
	if err := os.WriteFile(path, []byte("video"), 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	binDir := t.TempDir()
	argsPath := filepath.Join(binDir, "args")
	ffmpeg := filepath.Join(binDir, "ffmpeg")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + argsPath + "'\nprintf '%s' 'audio data'\n"
	if err := os.WriteFile(ffmpeg, []byte(script), 0755); err != nil {
		t.Fatalf("failed to write fake ffmpeg: %v", err)
	}
	t.Setenv("PATH", binDir)

	req := httptest.NewRequest(http.MethodGet, "/source/audio?path="+url.QueryEscape(path)+"&type=raw&stream=0%3A1&ext=aac", nil)
	req.Header.Set("X-Jellybrarian-Token", "test-secret")
	resp := httptest.NewRecorder()

	New(cfg).ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, resp.Code, resp.Body.String())
	}
	if resp.Body.String() != "audio data" {
		t.Fatalf("unexpected audio output: %q", resp.Body.String())
	}
	args, err := os.ReadFile(argsPath)
	if err != nil {
		t.Fatalf("failed to read ffmpeg args: %v", err)
	}
	for _, expected := range []string{"-map\n0:1\n", "-c:a\ncopy\n", "-f\nadts\n", "pipe:1\n"} {
		if !strings.Contains(string(args), expected) {
			t.Errorf("ffmpeg args missing %q: %s", expected, args)
		}
	}
}

func TestServeAudioRequiresRawExtension(t *testing.T) {
	cfg := testConfig(t)
	path := filepath.Join(cfg.Source, "inspect.mkv")
	if err := os.WriteFile(path, []byte("video"), 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/source/audio?path="+url.QueryEscape(path)+"&type=raw&stream=0%3A1", nil)
	req.Header.Set("X-Jellybrarian-Token", "test-secret")
	resp := httptest.NewRecorder()

	New(cfg).ServeHTTP(resp, req)

	if resp.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, resp.Code)
	}
}

func TestServeAudioRejectsUnknownRawExtension(t *testing.T) {
	cfg := testConfig(t)
	path := filepath.Join(cfg.Source, "inspect.mkv")
	if err := os.WriteFile(path, []byte("video"), 0644); err != nil {
		t.Fatalf("failed to write test file: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/source/audio?path="+url.QueryEscape(path)+"&type=raw&stream=0%3A1&ext=mp3", nil)
	req.Header.Set("X-Jellybrarian-Token", "test-secret")
	resp := httptest.NewRecorder()

	New(cfg).ServeHTTP(resp, req)

	if resp.Code != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, resp.Code)
	}
}

func testConfig(t *testing.T) *config.Config {
	t.Helper()

	root := t.TempDir()
	sourceDir := filepath.Join(root, "source")
	musicDir := filepath.Join(root, "music")
	for _, dir := range []string{sourceDir, musicDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatalf("failed to create dir %s: %v", dir, err)
		}
	}

	return &config.Config{
		Source:        sourceDir,
		AuthToken:     "test-secret",
		JellyfinMusic: []string{musicDir},
	}
}
