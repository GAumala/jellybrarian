package media

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// testEnv is a temp tree with source + three jellyfin library roots.
func newTestEnv(t *testing.T) testEnv {
	t.Helper()
	root := t.TempDir()
	e := testEnv{
		Source: filepath.Join(root, "source"),
		Music:  filepath.Join(root, "jellyfin", "music"),
		Movies: filepath.Join(root, "jellyfin", "movies"),
		TV:     filepath.Join(root, "jellyfin", "tv"),
	}
	for _, d := range []string{e.Source, e.Music, e.Movies, e.TV} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatalf("failed to create dir %s: %v", d, err)
		}
	}
	return e
}

type testEnv struct {
	Source string
	Music  string
	Movies string
	TV     string
}

func (e testEnv) mgrMusic() MediaManager {
	return MediaManager{SourceDir: e.Source, LibraryDir: e.Music}
}

func (e testEnv) mgrMovies() MediaManager {
	return MediaManager{SourceDir: e.Source, LibraryDir: e.Movies}
}

func (e testEnv) mgrTV() MediaManager {
	return MediaManager{SourceDir: e.Source, LibraryDir: e.TV}
}

// createFile creates a file with the given content inside dir.
func createFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("failed to create dir %s: %v", dir, err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
		t.Fatalf("failed to create file %s: %v", name, err)
	}
}

func TestListSource_Empty(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMusic()

	names, err := mgr.ListSource("", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(names) != 0 {
		t.Fatalf("expected empty list, got %v", names)
	}
}

func TestListSource_ReturnsEntries(t *testing.T) {
	env := newTestEnv(t)

	os.Mkdir(filepath.Join(env.Source, "Some Movie"), 0755)
	os.Mkdir(filepath.Join(env.Source, "Artist - Album"), 0755)
	os.WriteFile(filepath.Join(env.Source, "random.txt"), []byte("hi"), 0644)

	names, err := env.mgrMusic().ListSource("", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(names) != 3 {
		t.Fatalf("expected 3 entries, got %d: %v", len(names), names)
	}

	found := map[string]bool{}
	for _, n := range names {
		found[n] = true
	}
	for _, want := range []string{"Some Movie", "Artist - Album", "random.txt"} {
		if !found[want] {
			t.Errorf("expected %q in list, got %v", want, names)
		}
	}
}

func TestListSource_QueryTakesPriorityOverLimit(t *testing.T) {
	env := newTestEnv(t)
	for i, name := range []string{"The Matrix", "The Matrix Reloaded", "Inception"} {
		path := filepath.Join(env.Source, name)
		if err := os.Mkdir(path, 0755); err != nil {
			t.Fatalf("failed to create source entry %q: %v", name, err)
		}
		modified := time.Unix(0, int64(i+1))
		if err := os.Chtimes(path, modified, modified); err != nil {
			t.Fatalf("failed to set modification time for %q: %v", name, err)
		}
	}

	names, err := env.mgrMusic().ListSource("matrix", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(names) != 2 {
		t.Fatalf("expected both matching entries when q is set, got %v", names)
	}
	if names[0] != "The Matrix" || names[1] != "The Matrix Reloaded" {
		t.Fatalf("unexpected matching entries: %v", names)
	}
}

func TestOrganizeArtist_SingleDisc(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMusic()

	albumDir := filepath.Join(env.Source, "Metallica - Master of Puppets")
	createFile(t, albumDir, "01 - Battery.flac", "audio-data-1")
	createFile(t, albumDir, "02 - Master of Puppets.flac", "audio-data-2")

	linked, err := mgr.OrganizeArtist("Metallica")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(linked) != 2 {
		t.Fatalf("expected 2 linked files, got %d: %v", len(linked), linked)
	}

	destDir := filepath.Join(env.Music, "Metallica", "Master of Puppets")
	for _, name := range []string{"01 - Battery.flac", "02 - Master of Puppets.flac"} {
		path := filepath.Join(destDir, name)
		info, err := os.Stat(path)
		if err != nil {
			t.Errorf("expected file %s to exist: %v", path, err)
			continue
		}
		if info.IsDir() {
			t.Errorf("expected %s to be a file, not a directory", path)
		}
	}

	srcInfo, _ := os.Stat(filepath.Join(albumDir, "01 - Battery.flac"))
	dstInfo, _ := os.Stat(filepath.Join(destDir, "01 - Battery.flac"))
	if !os.SameFile(srcInfo, dstInfo) {
		t.Error("expected source and destination to be hard links (same inode)")
	}
}

func TestOrganizeArtist_LyricsSidecar(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMusic()

	albumDir := filepath.Join(env.Source, "Metallica - Master of Puppets")
	createFile(t, albumDir, "01 - Battery.flac", "audio")
	createFile(t, albumDir, "01 - Battery.lrc", "[00:01.00]Battery")

	if _, err := mgr.OrganizeArtist("Metallica"); err != nil {
		t.Fatalf("OrganizeArtist: %v", err)
	}

	src := filepath.Join(albumDir, "01 - Battery.lrc")
	dst := filepath.Join(env.Music, "Metallica", "Master of Puppets", "01 - Battery.lrc")
	if !os.SameFile(mustStat(t, src), mustStat(t, dst)) {
		t.Error("expected .lrc file to be hard linked")
	}
}

func TestAddMusicAlbum_LyricsOnly(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMusic()
	sourceDir := filepath.Join(env.Source, "Metallica - Master of Puppets")
	createFile(t, sourceDir, "01 - Battery.lrc", "[00:01.00]Battery")

	linked, err := mgr.AddMusicAlbum(
		"Metallica - Master of Puppets",
		"Metallica",
		"Master of Puppets",
		map[string]string{"01 - Battery.lrc": "01 - Battery.lrc"},
	)
	if err != nil {
		t.Fatalf("AddMusicAlbum: %v", err)
	}
	if len(linked) != 1 {
		t.Fatalf("expected 1 linked file, got %d: %v", len(linked), linked)
	}

	src := filepath.Join(sourceDir, "01 - Battery.lrc")
	dst := filepath.Join(env.Music, "Metallica", "Master of Puppets", "01 - Battery.lrc")
	if !os.SameFile(mustStat(t, src), mustStat(t, dst)) {
		t.Error("expected .lrc file to be hard linked")
	}
}

func TestAddMusicAlbum_AutoDiscover(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMusic()
	sourceDir := filepath.Join(env.Source, "Pink Floyd - The Wall")
	createFile(t, filepath.Join(sourceDir, "Disc 1"), "01 - In the Flesh.flac", "audio")
	createFile(t, filepath.Join(sourceDir, "Disc 1"), "01 - In the Flesh.lrc", "lyrics")
	createFile(t, filepath.Join(sourceDir, "Disc 2"), "01 - Hey You.flac", "audio")

	linked, err := mgr.AddMusicAlbum("Pink Floyd - The Wall", "Pink Floyd", "The Wall", nil)
	if err != nil {
		t.Fatalf("AddMusicAlbum: %v", err)
	}
	if len(linked) != 3 {
		t.Fatalf("expected 3 linked files, got %d: %v", len(linked), linked)
	}
	for _, rel := range []string{
		filepath.Join("Disc 1", "01 - In the Flesh.flac"),
		filepath.Join("Disc 1", "01 - In the Flesh.lrc"),
		filepath.Join("Disc 2", "01 - Hey You.flac"),
	} {
		src := filepath.Join(sourceDir, rel)
		dst := filepath.Join(env.Music, "Pink Floyd", "The Wall", rel)
		if !os.SameFile(mustStat(t, src), mustStat(t, dst)) {
			t.Errorf("expected %q to be hard linked", rel)
		}
	}
}

func TestAddMusicAlbum_RejectsInvalidPaths(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMusic()
	files := map[string]string{"lyrics.lrc": "lyrics.lrc"}

	for _, tc := range []struct {
		mediaPath string
		artist    string
		album     string
	}{
		{mediaPath: "../escape", artist: "Artist", album: "Album"},
		{mediaPath: ".", artist: "../escape", album: "Album"},
		{mediaPath: ".", artist: "Artist", album: "../escape"},
	} {
		if _, err := mgr.AddMusicAlbum(tc.mediaPath, tc.artist, tc.album, files); err == nil {
			t.Errorf("AddMusicAlbum(%q, %q, %q) expected error", tc.mediaPath, tc.artist, tc.album)
		}
	}
}

func TestOrganizeArtist_MultiDisc(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMusic()

	albumDir := filepath.Join(env.Source, "Pink Floyd - The Wall")
	createFile(t, filepath.Join(albumDir, "Disc 1"), "01 - In the Flesh.flac", "audio")
	createFile(t, filepath.Join(albumDir, "Disc 2"), "01 - Hey You.flac", "audio")

	linked, err := mgr.OrganizeArtist("Pink Floyd")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(linked) != 2 {
		t.Fatalf("expected 2 linked files, got %d: %v", len(linked), linked)
	}

	destBase := filepath.Join(env.Music, "Pink Floyd", "The Wall")
	for _, check := range []string{
		filepath.Join(destBase, "Disc 1", "01 - In the Flesh.flac"),
		filepath.Join(destBase, "Disc 2", "01 - Hey You.flac"),
	} {
		if _, err := os.Stat(check); err != nil {
			t.Errorf("expected file %s to exist: %v", check, err)
		}
	}
}

func TestOrganizeArtist_MultipleAlbums(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMusic()

	createFile(t, filepath.Join(env.Source, "Radiohead - OK Computer"), "01 - Airbag.flac", "audio")
	createFile(t, filepath.Join(env.Source, "Radiohead - Kid A"), "01 - Everything in Its Right Place.flac", "audio")

	linked, err := mgr.OrganizeArtist("Radiohead")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(linked) != 2 {
		t.Fatalf("expected 2 linked files, got %d: %v", len(linked), linked)
	}

	for _, path := range []string{
		filepath.Join(env.Music, "Radiohead", "OK Computer", "01 - Airbag.flac"),
		filepath.Join(env.Music, "Radiohead", "Kid A", "01 - Everything in Its Right Place.flac"),
	} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("expected file %s to exist: %v", path, err)
		}
	}
}

func TestOrganizeArtist_CaseInsensitive(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMusic()

	createFile(t, filepath.Join(env.Source, "TOOL - Lateralus"), "01 - The Grudge.flac", "audio")

	linked, err := mgr.OrganizeArtist("tool")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(linked) != 1 {
		t.Fatalf("expected 1 linked file, got %d: %v", len(linked), linked)
	}
}

func TestOrganizeArtist_SkipsExisting(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMusic()

	albumDir := filepath.Join(env.Source, "Deftones - White Pony")
	createFile(t, albumDir, "01 - Feiticeira.flac", "audio")

	_, err := mgr.OrganizeArtist("Deftones")
	if err != nil {
		t.Fatalf("first run: unexpected error: %v", err)
	}

	linked, err := mgr.OrganizeArtist("Deftones")
	if err != nil {
		t.Fatalf("second run: unexpected error: %v", err)
	}

	if len(linked) != 1 {
		t.Fatalf("expected 1 result, got %d: %v", len(linked), linked)
	}
	if filepath.Base(linked[0]) != "01 - Feiticeira.flac" {
		t.Errorf("expected destination path, got %q", linked[0])
	}
}

func TestOrganizeArtist_NoMatch(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMusic()

	_, err := mgr.OrganizeArtist("Nonexistent Artist")
	if err == nil {
		t.Fatal("expected error for no matching directories, got nil")
	}
}

func TestListLibraryTitles_TV(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrTV()

	names, err := mgr.ListLibraryTitles("", 0)
	if err != nil {
		t.Fatalf("ListLibraryTitles: %v", err)
	}
	if len(names) != 0 {
		t.Fatalf("expected no titles, got %v", names)
	}

	for i, title := range []string{"Breaking Bad (2008)", "Succession", "ONE PIECE (2023)"} {
		path := filepath.Join(env.TV, title)
		if err := os.Mkdir(path, 0755); err != nil {
			t.Fatalf("failed to create title directory: %v", err)
		}
		modified := time.Unix(0, int64(i+1))
		if err := os.Chtimes(path, modified, modified); err != nil {
			t.Fatalf("failed to set title modification time: %v", err)
		}
	}

	names, err = mgr.ListLibraryTitles("", 0)
	if err != nil {
		t.Fatalf("ListLibraryTitles: %v", err)
	}
	if len(names) != 3 {
		t.Fatalf("expected 3 titles, got %d: %v", len(names), names)
	}
	want := []string{"Breaking Bad (2008)", "ONE PIECE (2023)", "Succession"}
	for i, w := range want {
		if names[i] != w {
			t.Errorf("names[%d] = %q, want %q (order should be sorted)", i, names[i], w)
		}
	}

	names, err = mgr.ListLibraryTitles("", 2)
	if err != nil {
		t.Fatalf("ListLibraryTitles with limit: %v", err)
	}
	if len(names) != 2 || names[0] != "Succession" || names[1] != "ONE PIECE (2023)" {
		t.Fatalf("unexpected limited titles: %v", names)
	}

	names, err = mgr.ListLibraryTitles("e", 1)
	if err != nil {
		t.Fatalf("ListLibraryTitles with query: %v", err)
	}
	if len(names) != 3 {
		t.Fatalf("expected query to take priority over limit, got %v", names)
	}
}

func TestListLibraryTitles_Movies(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()

	names, err := mgr.ListLibraryTitles("", 0)
	if err != nil {
		t.Fatalf("ListLibraryTitles: %v", err)
	}
	if len(names) != 0 {
		t.Fatalf("expected no titles, got %v", names)
	}

	os.Mkdir(filepath.Join(env.Movies, "Inception (2010)"), 0755)
	os.Mkdir(filepath.Join(env.Movies, "The Lord of the Rings (2001)"), 0755)

	names, err = mgr.ListLibraryTitles("", 0)
	if err != nil {
		t.Fatalf("ListLibraryTitles: %v", err)
	}
	if len(names) != 2 {
		t.Fatalf("expected 2 titles, got %d: %v", len(names), names)
	}
}

func TestFilterTitlesByQuery(t *testing.T) {
	titles := []string{"Silicon Valley (2014)", "Succession", "ONE PIECE (2023)"}

	got := filterTitlesByQuery(titles, "")
	if len(got) != 3 {
		t.Fatalf("q empty: got %v", got)
	}

	got = filterTitlesByQuery(titles, "one")
	if len(got) != 1 || got[0] != "ONE PIECE (2023)" {
		t.Errorf("q=one: got %v", got)
	}

	got = filterTitlesByQuery(titles, "piece")
	if len(got) != 1 || got[0] != "ONE PIECE (2023)" {
		t.Errorf("q=piece: got %v", got)
	}

	got = filterTitlesByQuery(titles, "one piece")
	if len(got) != 1 || got[0] != "ONE PIECE (2023)" {
		t.Errorf("q=one piece: got %v", got)
	}

	got = filterTitlesByQuery(titles, "SUCCESSION")
	if len(got) != 1 || got[0] != "Succession" {
		t.Errorf("q=SUCCESSION: got %v", got)
	}

	got = filterTitlesByQuery([]string{"Café", "Office"}, "cafe")
	if len(got) != 1 || got[0] != "Café" {
		t.Errorf("accent: got %v", got)
	}
}

func TestFindVideoFiles(t *testing.T) {
	env := newTestEnv(t)
	showDir := filepath.Join(env.Source, "Breaking Bad")
	createFile(t, showDir, "Breaking.Bad.S01E01.Pilot.720p.WEB-DL.x264-GROUP.mkv", "video1")
	createFile(t, showDir, "other.txt", "ignore")
	createFile(t, showDir, "episode.mp4", "video2")
	subDir := filepath.Join(showDir, "sub")
	createFile(t, subDir, "nested.mkv", "video3")

	videos, err := FindVideoFiles(showDir)
	if err != nil {
		t.Fatalf("FindVideoFiles: %v", err)
	}
	if len(videos) != 3 {
		t.Fatalf("expected 3 video files, got %d: %v", len(videos), videos)
	}
	names := make(map[string]bool)
	for _, p := range videos {
		names[filepath.Base(p)] = true
	}
	for _, want := range []string{"Breaking.Bad.S01E01.Pilot.720p.WEB-DL.x264-GROUP.mkv", "episode.mp4", "nested.mkv"} {
		if !names[want] {
			t.Errorf("expected video %q in result", want)
		}
	}
}

func TestFindVideoFiles_SingleFile(t *testing.T) {
	env := newTestEnv(t)
	singleMkv := filepath.Join(env.Source, "movie.mkv")
	createFile(t, env.Source, "movie.mkv", "content")

	videos, err := FindVideoFiles(singleMkv)
	if err != nil {
		t.Fatalf("FindVideoFiles: %v", err)
	}
	if len(videos) != 1 || videos[0] != singleMkv {
		t.Fatalf("expected single path %q, got %v", singleMkv, videos)
	}

	txtPath := filepath.Join(env.Source, "readme.txt")
	createFile(t, env.Source, "readme.txt", "text")
	videos2, err := FindVideoFiles(txtPath)
	if err != nil {
		t.Fatalf("FindVideoFiles(txt): %v", err)
	}
	if len(videos2) != 0 {
		t.Fatalf("expected no videos for .txt file, got %v", videos2)
	}
}

func TestAddMovie_ErrNoVideoFiles(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()
	txtPath := filepath.Join(env.Source, "only.txt")
	if err := os.WriteFile(txtPath, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := mgr.AddMovie("only.txt", "Title", nil)
	var nv *ErrNoVideoFiles
	if !errors.As(err, &nv) {
		t.Fatalf("expected ErrNoVideoFiles, got %v", err)
	}
	if len(nv.Files) != 1 || nv.Files[0] != txtPath {
		t.Fatalf("Files = %v, want [%s]", nv.Files, txtPath)
	}
}

func TestAddTVSeason_ErrNoVideoFiles(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrTV()
	showDir := filepath.Join(env.Source, "EmptyShow")
	if err := os.MkdirAll(showDir, 0755); err != nil {
		t.Fatal(err)
	}
	createFile(t, showDir, "notes.txt", "no videos")
	_, err := mgr.AddTVSeason("EmptyShow", "Empty Show (2020)", nil)
	var nv *ErrNoVideoFiles
	if !errors.As(err, &nv) {
		t.Fatalf("expected ErrNoVideoFiles, got %v", err)
	}
	want := filepath.Join(showDir, "notes.txt")
	if len(nv.Files) != 1 || nv.Files[0] != want {
		t.Fatalf("Files = %v, want [%s]", nv.Files, want)
	}
}

// Spanish "Capitulo N" titles (no SxxExx / Exx) match production cases where every file is skipped.
func TestAddTVSeason_VideosPresentButNoneParsed(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrTV()

	showDir := filepath.Join(env.Source, "Nothing")
	if err := os.MkdirAll(showDir, 0755); err != nil {
		t.Fatal(err)
	}
	createFile(t, showDir, "Nada [2023] Capitulo 1 - Estar en el horno.mkv", "ep1")
	createFile(t, showDir, "Nada [2023] Capitulo 2 - Remar en dulce de leche.mkv", "ep2")

	linked, err := mgr.AddTVSeason("Nothing", "Nada (2023)", nil)
	if err != nil {
		t.Fatalf("AddTVSeason: %v", err)
	}
	if len(linked) != 0 {
		t.Fatalf("expected no linked files when episode parser skips all videos, got %v", linked)
	}

	libTitle := filepath.Join(env.TV, "Nada (2023)")
	if _, err := os.Stat(libTitle); !os.IsNotExist(err) {
		t.Fatalf("expected no library folder when nothing was linked, stat %q: %v", libTitle, err)
	}

	for _, base := range []string{
		"Nada [2023] Capitulo 1 - Estar en el horno.mkv",
		"Nada [2023] Capitulo 2 - Remar en dulce de leche.mkv",
	} {
		if GetSeasonEpisode(base, false) != nil {
			t.Fatalf("test assumption wrong: expected %q to be unparsed by GetSeasonEpisode", base)
		}
	}
}

func TestAddTVSeason(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrTV()

	showDir := filepath.Join(env.Source, "Breaking Bad")
	createFile(t, showDir, "Breaking.Bad.S01E01.Pilot.720p.WEB-DL.x264-GROUP.mkv", "pilot")
	createFile(t, showDir, "Breaking.Bad.S01E02.Cats.In.The.Bag.720p.mkv", "ep2")

	linked, err := mgr.AddTVSeason("Breaking Bad", "Breaking Bad (2008)", nil)
	if err != nil {
		t.Fatalf("AddTVSeason: %v", err)
	}
	if len(linked) != 2 {
		t.Fatalf("expected 2 linked files, got %d: %v", len(linked), linked)
	}

	destBase := filepath.Join(env.TV, "Breaking Bad (2008)", "Season 1")
	for _, name := range []string{"Breaking Bad (2008) - S01E01.mkv", "Breaking Bad (2008) - S01E02.mkv"} {
		destPath := filepath.Join(destBase, name)
		info, err := os.Stat(destPath)
		if err != nil {
			t.Errorf("expected file %s to exist: %v", destPath, err)
			continue
		}
		if info.IsDir() {
			t.Errorf("expected %s to be a file, not a directory", destPath)
		}
	}

	src1 := filepath.Join(showDir, "Breaking.Bad.S01E01.Pilot.720p.WEB-DL.x264-GROUP.mkv")
	dst1 := filepath.Join(destBase, "Breaking Bad (2008) - S01E01.mkv")
	srcInfo, _ := os.Stat(src1)
	dstInfo, _ := os.Stat(dst1)
	if !os.SameFile(srcInfo, dstInfo) {
		t.Error("expected source and destination S01E01 to be hard links (same inode)")
	}

	src2 := filepath.Join(showDir, "Breaking.Bad.S01E02.Cats.In.The.Bag.720p.mkv")
	dst2 := filepath.Join(destBase, "Breaking Bad (2008) - S01E02.mkv")
	srcInfo2, _ := os.Stat(src2)
	dstInfo2, _ := os.Stat(dst2)
	if !os.SameFile(srcInfo2, dstInfo2) {
		t.Error("expected source and destination S01E02 to be hard links (same inode)")
	}
}

func TestAddMovie_SingleFile(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()

	createFile(t, env.Source, "Inception.2010.1080p.mkv", "movie-content")

	linked, err := mgr.AddMovie("Inception.2010.1080p.mkv", "Inception (2010)", nil)
	if err != nil {
		t.Fatalf("AddMovie: %v", err)
	}
	if len(linked) != 1 {
		t.Fatalf("expected 1 linked file, got %d: %v", len(linked), linked)
	}

	destPath := filepath.Join(env.Movies, "Inception (2010)", "Inception (2010).mkv")
	if linked[0] != destPath {
		t.Errorf("expected %q, got %q", destPath, linked[0])
	}
	info, err := os.Stat(destPath)
	if err != nil {
		t.Fatalf("destination file missing: %v", err)
	}
	if info.IsDir() {
		t.Error("expected destination to be a file")
	}
	srcPath := filepath.Join(env.Source, "Inception.2010.1080p.mkv")
	srcInfo, _ := os.Stat(srcPath)
	if !os.SameFile(srcInfo, info) {
		t.Error("expected source and destination to be hard links (same inode)")
	}
}

func TestAddMovie_MultipleParts(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()

	movieDir := filepath.Join(env.Source, "Lord of the Rings")
	createFile(t, movieDir, "part1.mkv", "part1")
	createFile(t, movieDir, "part2.mkv", "part2")

	linked, err := mgr.AddMovie("Lord of the Rings", "The Lord of the Rings (2001)", nil)
	if err != nil {
		t.Fatalf("AddMovie: %v", err)
	}
	if len(linked) != 2 {
		t.Fatalf("expected 2 linked files, got %d: %v", len(linked), linked)
	}

	base := filepath.Join(env.Movies, "The Lord of the Rings (2001)")
	wantPaths := []string{
		filepath.Join(base, "The Lord of the Rings (2001)-part-1.mkv"),
		filepath.Join(base, "The Lord of the Rings (2001)-part-2.mkv"),
	}
	for _, destPath := range wantPaths {
		var found bool
		for _, p := range linked {
			if p == destPath {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected linked to contain %q, got %v", destPath, linked)
		}
		if _, err := os.Stat(destPath); err != nil {
			t.Errorf("file %s missing: %v", destPath, err)
		}
	}
	src1 := filepath.Join(movieDir, "part1.mkv")
	dst1 := filepath.Join(base, "The Lord of the Rings (2001)-part-1.mkv")
	if !os.SameFile(mustStat(t, src1), mustStat(t, dst1)) {
		t.Error("part1: expected hard link")
	}
}

func TestAddMovie_AudioAndSubtitles(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()

	movieDir := filepath.Join(env.Source, "Dune")
	createFile(t, movieDir, "Dune.2021.1080p.mkv", "video")
	createFile(t, movieDir, "Dune.2021.es.aac", "spanish-audio")
	createFile(t, movieDir, "Dune.2021.en.srt", "english-subs")

	linked, err := mgr.AddMovie("Dune", "Dune (2021)", nil)
	if err != nil {
		t.Fatalf("AddMovie: %v", err)
	}
	if len(linked) != 3 {
		t.Fatalf("expected 3 linked files (video + audio + sub), got %d: %v", len(linked), linked)
	}

	base := filepath.Join(env.Movies, "Dune (2021)")
	wantNames := map[string]bool{
		"Dune (2021).mkv":    true,
		"Dune (2021).es.aac": true,
		"Dune (2021).en.srt": true,
	}
	for _, path := range linked {
		name := filepath.Base(path)
		if !wantNames[name] {
			t.Errorf("unexpected linked file: %s", path)
		}
	}
	srcAac := filepath.Join(movieDir, "Dune.2021.es.aac")
	dstAac := filepath.Join(base, "Dune (2021).es.aac")
	if !os.SameFile(mustStat(t, srcAac), mustStat(t, dstAac)) {
		t.Error("expected .es.aac to be hard linked")
	}
	srcSrt := filepath.Join(movieDir, "Dune.2021.en.srt")
	dstSrt := filepath.Join(base, "Dune (2021).en.srt")
	if !os.SameFile(mustStat(t, srcSrt), mustStat(t, dstSrt)) {
		t.Error("expected .en.srt to be hard linked")
	}
}

func TestAddMovie_ThreeLetterLangAndPlainSrt(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()

	movieDir := filepath.Join(env.Source, "Alien")
	createFile(t, movieDir, "Alien.1979.mkv", "video")
	createFile(t, movieDir, "Alien.1979.eng.srt", "english-subs")
	createFile(t, movieDir, "Alien.1979.srt", "no-lang-subs")
	createFile(t, movieDir, "Alien.1979.spa.aac", "spanish-audio")

	linked, err := mgr.AddMovie("Alien", "Alien (1979)", nil)
	if err != nil {
		t.Fatalf("AddMovie: %v", err)
	}
	if len(linked) != 4 {
		t.Fatalf("expected 4 linked files, got %d: %v", len(linked), linked)
	}

	wantNames := map[string]bool{
		"Alien (1979).mkv":    true,
		"Alien (1979).en.srt": true, // eng -> en
		"Alien (1979).srt":    true, // plain .srt, no lang
		"Alien (1979).es.aac": true, // spa -> es
	}
	for _, path := range linked {
		name := filepath.Base(path)
		if !wantNames[name] {
			t.Errorf("unexpected linked file: %s", path)
		}
	}
}

func TestDelistTitle_Movies_RemovesLibraryOnly(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()
	createFile(t, env.Source, "Inception.2010.1080p.mkv", "movie-content")
	if _, err := mgr.AddMovie("Inception.2010.1080p.mkv", "Inception (2010)", nil); err != nil {
		t.Fatalf("AddMovie: %v", err)
	}
	libDir := filepath.Join(env.Movies, "Inception (2010)")
	if _, err := os.Stat(libDir); err != nil {
		t.Fatalf("library dir missing: %v", err)
	}
	srcPath := filepath.Join(env.Source, "Inception.2010.1080p.mkv")
	if err := mgr.DelistTitle("Inception (2010)"); err != nil {
		t.Fatalf("DelistTitle: %v", err)
	}
	if _, err := os.Stat(libDir); !os.IsNotExist(err) {
		t.Fatal("expected library folder removed")
	}
	if _, err := os.Stat(srcPath); err != nil {
		t.Fatalf("source file should remain: %v", err)
	}
}

func TestDelistTitle_TV(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrTV()
	showDir := filepath.Join(env.Source, "Show")
	createFile(t, showDir, "Show.S01E01.mkv", "ep1")
	if _, err := mgr.AddTVSeason("Show", "My Show (2020)", nil); err != nil {
		t.Fatalf("AddTVSeason: %v", err)
	}
	libDir := filepath.Join(env.TV, "My Show (2020)")
	if err := mgr.DelistTitle("My Show (2020)"); err != nil {
		t.Fatalf("DelistTitle: %v", err)
	}
	if _, err := os.Stat(libDir); !os.IsNotExist(err) {
		t.Fatal("expected TV library folder removed")
	}
}

func TestDelistTitle_MissingIsNoOp(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()
	if err := mgr.DelistTitle("Does Not Exist"); err != nil {
		t.Fatalf("delisting missing title should succeed, got: %v", err)
	}
}

func TestDelistTitle_InvalidTitle(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()
	err := mgr.DelistTitle("../escape")
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, ErrInvalidLibraryTitle) {
		t.Fatalf("expected ErrInvalidLibraryTitle, got %v", err)
	}
}

func TestDelistArtist_RemovesLibraryOnly(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMusic()
	albumDir := filepath.Join(env.Source, "Radiohead - Kid A")
	createFile(t, albumDir, "01 - Everything in Its Right Place.flac", "audio")
	if _, err := mgr.OrganizeArtist("Radiohead"); err != nil {
		t.Fatalf("OrganizeArtist: %v", err)
	}

	artistDir := filepath.Join(env.Music, "Radiohead")
	if _, err := os.Stat(artistDir); err != nil {
		t.Fatalf("artist dir missing: %v", err)
	}

	if err := mgr.DelistArtist("Radiohead"); err != nil {
		t.Fatalf("DelistArtist: %v", err)
	}
	if _, err := os.Stat(artistDir); !os.IsNotExist(err) {
		t.Fatal("expected artist library folder removed")
	}
	if _, err := os.Stat(filepath.Join(albumDir, "01 - Everything in Its Right Place.flac")); err != nil {
		t.Fatalf("source file should remain: %v", err)
	}
}

func TestDelistArtist_InvalidArtist(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMusic()
	err := mgr.DelistArtist("../escape")
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, ErrInvalidLibraryTitle) {
		t.Fatalf("expected ErrInvalidLibraryTitle, got %v", err)
	}
}

func TestListTitleFiles_Movies(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()

	os.Mkdir(filepath.Join(env.Movies, "Inception (2010)"), 0755)
	files, err := mgr.ListTitleFiles("Inception (2010)")
	if err != nil {
		t.Fatalf("ListTitleFiles: %v", err)
	}
	if len(files) != 0 {
		t.Fatalf("expected empty list, got %v", files)
	}

	createFile(t, filepath.Join(env.Movies, "Inception (2010)"), "Inception (2010).mkv", "video")
	createFile(t, filepath.Join(env.Movies, "Inception (2010)"), "Inception (2010).en.srt", "subs")

	files, err = mgr.ListTitleFiles("Inception (2010)")
	if err != nil {
		t.Fatalf("ListTitleFiles: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %d: %v", len(files), files)
	}
	want := []string{
		filepath.Join(env.Movies, "Inception (2010)", "Inception (2010).en.srt"),
		filepath.Join(env.Movies, "Inception (2010)", "Inception (2010).mkv"),
	}
	for i, w := range want {
		if files[i] != w {
			t.Errorf("files[%d] = %q, want %q", i, files[i], w)
		}
	}
}

func TestListTitleFiles_TV(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrTV()

	os.Mkdir(filepath.Join(env.TV, "Breaking Bad (2008)"), 0755)
	os.Mkdir(filepath.Join(env.TV, "Breaking Bad (2008)", "Season 1"), 0755)
	createFile(t, filepath.Join(env.TV, "Breaking Bad (2008)", "Season 1"), "Breaking Bad (2008) - S01E01.mkv", "ep1")
	createFile(t, filepath.Join(env.TV, "Breaking Bad (2008)", "Season 1"), "Breaking Bad (2008) - S01E02.mkv", "ep2")

	files, err := mgr.ListTitleFiles("Breaking Bad (2008)")
	if err != nil {
		t.Fatalf("ListTitleFiles: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %d: %v", len(files), files)
	}
}

func TestListAlbumFiles(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMusic()
	albumDir := filepath.Join(env.Music, "Metallica", "Master of Puppets")
	createFile(t, albumDir, "01 - Battery.flac", "audio")
	createFile(t, albumDir, "01 - Battery.lrc", "lyrics")

	files, err := mgr.ListAlbumFiles("Metallica", "Master of Puppets")
	if err != nil {
		t.Fatalf("ListAlbumFiles: %v", err)
	}
	want := []string{
		filepath.Join(albumDir, "01 - Battery.flac"),
		filepath.Join(albumDir, "01 - Battery.lrc"),
	}
	if len(files) != len(want) {
		t.Fatalf("expected %d files, got %d: %v", len(want), len(files), files)
	}
	for i := range want {
		if files[i] != want[i] {
			t.Errorf("files[%d] = %q, want %q", i, files[i], want[i])
		}
	}
}

func TestListArtistAlbums(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMusic()
	artistDir := filepath.Join(env.Music, "Radiohead")
	for _, album := range []string{"OK Computer", "Kid A"} {
		if err := os.MkdirAll(filepath.Join(artistDir, album), 0755); err != nil {
			t.Fatalf("failed to create album directory: %v", err)
		}
	}
	createFile(t, artistDir, "artist.nfo", "metadata")

	albums, err := mgr.ListArtistAlbums("Radiohead")
	if err != nil {
		t.Fatalf("ListArtistAlbums: %v", err)
	}
	want := []string{"Kid A", "OK Computer"}
	if len(albums) != len(want) {
		t.Fatalf("expected %d albums, got %d: %v", len(want), len(albums), albums)
	}
	for i := range want {
		if albums[i] != want[i] {
			t.Errorf("albums[%d] = %q, want %q", i, albums[i], want[i])
		}
	}
}

func TestListArtistAlbums_InvalidArtist(t *testing.T) {
	mgr := newTestEnv(t).mgrMusic()
	for _, artist := range []string{"", "../escape", "Missing"} {
		if _, err := mgr.ListArtistAlbums(artist); !errors.Is(err, ErrInvalidLibraryTitle) {
			t.Errorf("ListArtistAlbums(%q) error = %v, want ErrInvalidLibraryTitle", artist, err)
		}
	}
}

func TestListAlbumFiles_InvalidPath(t *testing.T) {
	mgr := newTestEnv(t).mgrMusic()
	for _, tc := range []struct {
		artist string
		album  string
	}{
		{artist: "../escape", album: "Album"},
		{artist: "Artist", album: "../escape"},
		{artist: "Artist", album: ""},
	} {
		if _, err := mgr.ListAlbumFiles(tc.artist, tc.album); !errors.Is(err, ErrInvalidLibraryTitle) {
			t.Errorf("ListAlbumFiles(%q, %q) error = %v, want ErrInvalidLibraryTitle", tc.artist, tc.album, err)
		}
	}
}

func TestListTitleFiles_InvalidTitle(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()

	_, err := mgr.ListTitleFiles("../escape")
	if err == nil {
		t.Fatal("expected error for invalid title")
	}
	if !errors.Is(err, ErrInvalidLibraryTitle) {
		t.Errorf("expected ErrInvalidLibraryTitle, got %v", err)
	}
}

func TestListTitleFiles_TitleNotFound(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()

	_, err := mgr.ListTitleFiles("Nonexistent Movie")
	if err == nil {
		t.Fatal("expected error for nonexistent title")
	}
	if !errors.Is(err, ErrInvalidLibraryTitle) {
		t.Errorf("expected ErrInvalidLibraryTitle, got %v", err)
	}
}

func TestListSourceFiles_EmptyDir(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()

	os.Mkdir(filepath.Join(env.Source, "SomeMovie"), 0755)
	files, err := mgr.ListSourceFiles("SomeMovie")
	if err != nil {
		t.Fatalf("ListSourceFiles: %v", err)
	}
	if len(files) != 0 {
		t.Fatalf("expected empty list, got %v", files)
	}
}

func TestListSourceFiles_WithFiles(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()

	createFile(t, filepath.Join(env.Source, "SomeMovie"), "video1.mkv", "content")
	createFile(t, filepath.Join(env.Source, "SomeMovie"), "video2.mp4", "content")
	createFile(t, filepath.Join(env.Source, "SomeMovie", "subdir"), "video3.mkv", "content")

	files, err := mgr.ListSourceFiles("SomeMovie")
	if err != nil {
		t.Fatalf("ListSourceFiles: %v", err)
	}
	if len(files) != 3 {
		t.Fatalf("expected 3 files, got %d: %v", len(files), files)
	}
	for _, f := range files {
		if filepath.Dir(f) != filepath.Join(env.Source, "SomeMovie") {
			if filepath.Dir(filepath.Dir(f)) != filepath.Join(env.Source, "SomeMovie") {
				t.Errorf("file %q not under SomeMovie", f)
			}
		}
	}
}

func TestListSourceFiles_InvalidTitle(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()

	_, err := mgr.ListSourceFiles("../escape")
	if err == nil {
		t.Fatal("expected error for invalid title")
	}
}

func TestListSourceFiles_TitleNotFound(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()

	_, err := mgr.ListSourceFiles("Nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent title")
	}
}

func TestListSourceFiles_EmptyTitle(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()

	_, err := mgr.ListSourceFiles("")
	if err == nil {
		t.Fatal("expected error for empty title")
	}
}

func TestAddMovie_WithFilesMap(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()

	createFile(t, env.Source, "movie.mkv", "video-content")
	createFile(t, env.Source, "audio.es.aac", "spanish-audio")

	files := map[string]string{
		"movie.mkv":    "Inception (2010).mkv",
		"audio.es.aac": "Inception (2010).es.aac",
	}
	linked, err := mgr.AddMovie(".", "Inception (2010)", files)
	if err != nil {
		t.Fatalf("AddMovie with files map: %v", err)
	}
	if len(linked) != 2 {
		t.Fatalf("expected 2 linked files, got %d: %v", len(linked), linked)
	}
	destDir := filepath.Join(env.Movies, "Inception (2010)")
	for _, name := range []string{"Inception (2010).mkv", "Inception (2010).es.aac"} {
		path := filepath.Join(destDir, name)
		if _, err := os.Stat(path); err != nil {
			t.Errorf("expected file %s to exist: %v", path, err)
		}
	}
}

func TestAddMovie_WithFilesMap_SubtitleOnly(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()
	createFile(t, filepath.Join(env.Source, "Inception"), "subtitle.srt", "subtitles")

	linked, err := mgr.AddMovie("Inception", "Inception (2010)", map[string]string{
		"subtitle.srt": "Inception (2010).en.srt",
	})
	if err != nil {
		t.Fatalf("AddMovie with subtitle-only files map: %v", err)
	}
	if len(linked) != 1 {
		t.Fatalf("expected 1 linked file, got %d: %v", len(linked), linked)
	}
	dst := filepath.Join(env.Movies, "Inception (2010)", "Inception (2010).en.srt")
	if _, err := os.Stat(dst); err != nil {
		t.Fatalf("expected subtitle at %q: %v", dst, err)
	}
}

func TestAddTVSeason_WithFilesMap(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrTV()

	createFile(t, env.Source, "ep1.mkv", "video1")
	createFile(t, env.Source, "ep2.mkv", "video2")

	files := map[string]string{
		"ep1.mkv": "Season 1/My Show (2020) - S01E01.mkv",
		"ep2.mkv": "Season 1/My Show (2020) - S01E02.mkv",
	}
	linked, err := mgr.AddTVSeason(".", "My Show (2020)", files)
	if err != nil {
		t.Fatalf("AddTVSeason with files map: %v", err)
	}
	if len(linked) != 2 {
		t.Fatalf("expected 2 linked files, got %d: %v", len(linked), linked)
	}
	seasonDir := filepath.Join(env.TV, "My Show (2020)", "Season 1")
	for _, name := range []string{"My Show (2020) - S01E01.mkv", "My Show (2020) - S01E02.mkv"} {
		path := filepath.Join(seasonDir, name)
		if _, err := os.Stat(path); err != nil {
			t.Errorf("expected file %s to exist: %v", path, err)
		}
	}
}

func TestAddMovie_WithFilesMap_EscapingSource(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()

	files := map[string]string{
		"../../../etc/passwd": "movie.mkv",
	}
	_, err := mgr.AddMovie("SomeDir", "Title", files)
	if err == nil {
		t.Fatal("expected error for escaping source path")
	}
}

func TestAddMovie_WithFilesMap_EscapingDest(t *testing.T) {
	env := newTestEnv(t)
	mgr := env.mgrMovies()

	os.Mkdir(filepath.Join(env.Source, "SomeDir"), 0755)
	createFile(t, filepath.Join(env.Source, "SomeDir"), "movie.mkv", "video")

	files := map[string]string{
		"movie.mkv": "../../../etc/passwd",
	}
	_, err := mgr.AddMovie("SomeDir", "Title", files)
	if err == nil {
		t.Fatal("expected error for escaping destination path")
	}
}

func mustStat(t *testing.T, path string) os.FileInfo {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %q: %v", path, err)
	}
	return info
}
