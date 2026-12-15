package media

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"jellybrarian/text"
)

// ErrInvalidLibraryTitle is returned when LibraryDir/title is not a direct child folder of LibraryDir.
var ErrInvalidLibraryTitle = errors.New("invalid library title")

// ErrNoVideoFiles is returned by AddTVSeason and AddMovie when no .mp4 or .mkv files exist at the
// source path. Files is every file path under that source (one element if the path is a single file;
// a recursive listing if it is a directory) so callers can see what was present.
type ErrNoVideoFiles struct {
	SrcDir string
	Files  []string
}

func (e *ErrNoVideoFiles) Error() string {
	return fmt.Sprintf("no video files (.mp4/.mkv) found under %q (%d file(s) in path)", e.SrcDir, len(e.Files))
}

type albumInfo struct {
	artist string
	title  string
	path   string
}

type MediaManager struct {
	SourceDir  string
	LibraryDir string
}

// ListSource returns entries in the source dir sorted by modification time ascending (oldest first).
// If q is non-empty, only entries matching all query keywords are returned and limit is ignored.
// If q is empty and limit > 0, only the most recent limit entries are returned.
func (mgr MediaManager) ListSource(q string, limit int) ([]string, error) {
	entries, err := os.ReadDir(mgr.SourceDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read dir: %w", err)
	}

	type entry struct {
		name    string
		modTime int64
	}

	items := make([]entry, 0, len(entries))
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}
		items = append(items, entry{name: e.Name(), modTime: info.ModTime().UnixNano()})
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].modTime < items[j].modTime
	})

	names := make([]string, len(items))
	for i, item := range items {
		names[i] = item.name
	}
	names = filterTitlesByQuery(names, q)

	if strings.TrimSpace(q) == "" && limit > 0 && limit < len(names) {
		names = names[len(names)-limit:]
	}

	return names, nil
}

// ListSourceFiles returns all file paths under SourceDir/title, recursively.
func (mgr MediaManager) ListSourceFiles(title string) ([]string, error) {
	if title == "" {
		return nil, fmt.Errorf("title must not be empty")
	}
	dir := filepath.Join(mgr.SourceDir, title)
	cleanSource := filepath.Clean(mgr.SourceDir)
	cleanDir := filepath.Clean(dir)
	if cleanDir == cleanSource {
		return nil, fmt.Errorf("title must name a folder inside the source directory")
	}
	if filepath.Clean(filepath.Dir(cleanDir)) != cleanSource {
		return nil, fmt.Errorf("title must be a direct child folder of the source directory")
	}
	if _, err := os.Stat(dir); err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("title %q not found in source directory", title)
		}
		return nil, fmt.Errorf("failed to stat source directory %q: %w", dir, err)
	}
	return listAllFilesUnder(dir)
}

// listJellyfinDirNames returns the names of immediate subdirectories under path, sorted alphabetically.
func listJellyfinDirNames(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read dir %q: %w", path, err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}

func listJellyfinDirNamesByModTime(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read dir %q: %w", path, err)
	}
	type entry struct {
		name    string
		modTime int64
	}
	var dirs []entry
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		dirs = append(dirs, entry{name: e.Name(), modTime: info.ModTime().UnixNano()})
	}
	sort.Slice(dirs, func(i, j int) bool {
		return dirs[i].modTime < dirs[j].modTime
	})
	names := make([]string, len(dirs))
	for i, dir := range dirs {
		names[i] = dir.name
	}
	return names, nil
}

// filterTitlesByQuery returns titles that match all space-separated keywords in q.
// Matching is case-insensitive and accent-insensitive. If q is empty, all titles are returned.
func filterTitlesByQuery(titles []string, q string) []string {
	q = strings.TrimSpace(q)
	if q == "" {
		return titles
	}
	normQuery := text.NormalizeForSearch(q)
	tokens := strings.Fields(normQuery)
	if len(tokens) == 0 {
		return titles
	}
	var out []string
	for _, title := range titles {
		normTitle := text.NormalizeForSearch(title)
		allMatch := true
		for _, tok := range tokens {
			if !strings.Contains(normTitle, tok) {
				allMatch = false
				break
			}
		}
		if allMatch {
			out = append(out, title)
		}
	}
	return out
}

// ListLibraryTitles returns subdirectory names under the selected library dir (movies or TV),
// sorted alphabetically. If q is non-empty, results are filtered by keyword search (case and
// accent insensitive) and limit is ignored. If q is empty and limit > 0, only the most recently
// modified limit titles are returned, sorted oldest to newest.
func (mgr MediaManager) ListLibraryTitles(q string, limit int) ([]string, error) {
	if strings.TrimSpace(q) == "" && limit > 0 {
		names, err := listJellyfinDirNamesByModTime(mgr.LibraryDir)
		if err != nil {
			return nil, err
		}
		if limit < len(names) {
			names = names[len(names)-limit:]
		}
		return names, nil
	}

	names, err := listJellyfinDirNames(mgr.LibraryDir)
	if err != nil {
		return nil, err
	}
	names = filterTitlesByQuery(names, q)
	return names, nil
}

// resolveLibraryTitleDir returns filepath.Join(LibraryDir, title) after validating that the path is
// a direct child of LibraryDir: not the library root itself, not outside it, and not nested deeper
// (e.g. no extra path segments in title). Join + Clean encode the same rules as manual string checks.
func (mgr MediaManager) resolveLibraryTitleDir(title string) (string, error) {
	dir := filepath.Join(mgr.LibraryDir, title)
	cleanLib := filepath.Clean(mgr.LibraryDir)
	cleanDir := filepath.Clean(dir)
	if cleanDir == cleanLib {
		return "", fmt.Errorf("%w: title must name a folder inside the library directory", ErrInvalidLibraryTitle)
	}
	if filepath.Clean(filepath.Dir(cleanDir)) != cleanLib {
		return "", fmt.Errorf("%w: title must be a direct child folder of the library directory", ErrInvalidLibraryTitle)
	}
	return dir, nil
}

// ListTitleFiles returns all file paths under LibraryDir/title, recursively.
func (mgr MediaManager) ListTitleFiles(title string) ([]string, error) {
	dir, err := mgr.resolveLibraryTitleDir(title)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(dir); err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%w: the provided title %q was not found in the library", ErrInvalidLibraryTitle, title)
		}
		return nil, fmt.Errorf("failed to stat title directory %q: %w", dir, err)
	}
	return listAllFilesUnder(dir)
}

// ListArtistAlbums returns album directory names directly under LibraryDir/artist.
func (mgr MediaManager) ListArtistAlbums(artist string) ([]string, error) {
	artistDir, err := mgr.resolveLibraryTitleDir(artist)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(artistDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%w: artist %q was not found in the library", ErrInvalidLibraryTitle, artist)
		}
		return nil, fmt.Errorf("failed to stat artist directory %q: %w", artistDir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%w: artist %q is not a directory", ErrInvalidLibraryTitle, artist)
	}
	return listJellyfinDirNames(artistDir)
}

// ListAlbumFiles returns all file paths under LibraryDir/artist/album, recursively.
func (mgr MediaManager) ListAlbumFiles(artist, album string) ([]string, error) {
	albumDir, err := mgr.resolveLibraryAlbumDir(artist, album)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(albumDir); err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("%w: album %q by %q was not found in the library", ErrInvalidLibraryTitle, album, artist)
		}
		return nil, fmt.Errorf("failed to stat album directory %q: %w", albumDir, err)
	}
	return listAllFilesUnder(albumDir)
}

func (mgr MediaManager) resolveLibraryAlbumDir(artist, album string) (string, error) {
	artistDir, err := mgr.resolveLibraryTitleDir(artist)
	if err != nil {
		return "", err
	}
	albumMgr := MediaManager{LibraryDir: artistDir}
	return albumMgr.resolveLibraryTitleDir(album)
}

// DelistTitle removes the library folder LibraryDir/title (hardlinks and files created under it).
// Files under SourceDir are not deleted. If the folder is already absent, DelistTitle succeeds (idempotent).
func (mgr MediaManager) DelistTitle(title string) error {
	dir, err := mgr.resolveLibraryTitleDir(title)
	if err != nil {
		return err
	}
	fi, err := os.Stat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("cannot access library directory %q: %w", dir, err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("library entry %q is not a directory", title)
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("failed to remove library directory %q: %w", dir, err)
	}
	return nil
}

// DelistArtist removes the music library folder LibraryDir/artist.
// Files under SourceDir are not deleted. If the folder is already absent, DelistArtist succeeds.
func (mgr MediaManager) DelistArtist(artist string) error {
	return mgr.DelistTitle(artist)
}

// OrganizeArtist finds all directories in the source dir matching "<artist> - <album>"
// and hard-links their contents into LibraryDir/<artist>/<album>/.
// Multi-disc albums (subdirectories instead of files) are placed under Disc <N>/.
func (mgr MediaManager) OrganizeArtist(artist string) ([]string, error) {
	entries, err := os.ReadDir(mgr.SourceDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read source dir: %w", err)
	}

	prefix := strings.ToLower(artist) + " - "
	var organized []string

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(e.Name()), prefix) {
			continue
		}

		// Parse album name: everything after "<artist> - "
		title := strings.TrimSpace(e.Name()[len(prefix):])
		if title == "" {
			continue
		}

		albumPath := filepath.Join(mgr.SourceDir, e.Name())
		info := albumInfo{artist, title, albumPath}
		result, err := mgr.organizeAlbum(info)
		if err != nil {
			return organized, fmt.Errorf("failed to organize %q: %w", e.Name(), err)
		}
		organized = append(organized, result...)
	}

	if len(organized) == 0 {
		return nil, fmt.Errorf("no directories found matching artist %q", artist)
	}

	return organized, nil
}

// AddMusicAlbum hard-links files under SourceDir/sourcePath into LibraryDir/artist/album.
// If files is non-empty, it maps paths relative to sourcePath to paths relative to the album.
// Otherwise, every file is discovered and its relative layout is preserved.
func (mgr MediaManager) AddMusicAlbum(sourcePath, artist, album string, files map[string]string) ([]string, error) {
	srcBase, err := validateRelPath(mgr.SourceDir, sourcePath, "source")
	if err != nil {
		return nil, err
	}
	dstBase, err := mgr.resolveLibraryAlbumDir(artist, album)
	if err != nil {
		return nil, err
	}

	if len(files) > 0 {
		links, err := buildLinksFromMap(srcBase, dstBase, files)
		if err != nil {
			return nil, err
		}
		return hardlinkFiles(links)
	}

	sources, err := listAllFilesUnder(srcBase)
	if err != nil {
		return nil, fmt.Errorf("failed to list album files: %w", err)
	}
	if len(sources) == 0 {
		return nil, fmt.Errorf("no files found under %q", srcBase)
	}
	links := make(map[string]string, len(sources))
	info, err := os.Stat(srcBase)
	if err != nil {
		return nil, err
	}
	for _, src := range sources {
		dstRel := filepath.Base(src)
		if info.IsDir() {
			dstRel, err = filepath.Rel(srcBase, src)
			if err != nil {
				return nil, fmt.Errorf("failed to resolve album file %q: %w", src, err)
			}
		}
		links[src] = filepath.Join(dstBase, dstRel)
	}
	return hardlinkFiles(links)
}

func (mgr MediaManager) organizeAlbum(album albumInfo) ([]string, error) {
	entries, err := os.ReadDir(album.path)
	if err != nil {
		return nil, err
	}

	hasDiscDirs := false
	for _, e := range entries {
		if e.IsDir() {
			hasDiscDirs = true
			break
		}
	}

	destBase := filepath.Join(mgr.LibraryDir, album.artist, album.title)
	links := make(map[string]string)

	if hasDiscDirs {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			discNum, err := parseDiscNumber(e.Name())
			if err != nil {
				return nil, fmt.Errorf("could not parse disc number from %q: %w", e.Name(), err)
			}
			discDir := filepath.Join(album.path, e.Name())
			discEntries, err := os.ReadDir(discDir)
			if err != nil {
				return nil, err
			}
			destDisc := filepath.Join(destBase, fmt.Sprintf("Disc %d", discNum))
			for _, de := range discEntries {
				if !de.IsDir() {
					links[filepath.Join(discDir, de.Name())] = filepath.Join(destDisc, de.Name())
				}
			}
		}
	} else {
		for _, e := range entries {
			if !e.IsDir() {
				links[filepath.Join(album.path, e.Name())] = filepath.Join(destBase, e.Name())
			}
		}
	}

	return hardlinkFiles(links)
}

// hardlinkFiles creates hard links for each src -> dst pair. Creates parent dirs as needed.
// If a destination already exists, it is removed and replaced by the new hard link.
// On first link failure, returns the list built so far and the error.
func hardlinkFiles(links map[string]string) ([]string, error) {
	var linked []string
	for src, dst := range links {
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return linked, fmt.Errorf("failed to create dir %q: %w", filepath.Dir(dst), err)
		}
		if _, err := os.Stat(dst); err == nil {
			os.Remove(dst)
		}
		if err := os.Link(src, dst); err != nil {
			return linked, fmt.Errorf("failed to link %q -> %q: %w", src, dst, err)
		}
		linked = append(linked, dst)
	}
	return linked, nil
}

// validateRelPath validates that rel is a safe relative path under base.
// Returns the absolute path if valid, or an error if the path escapes base.
func validateRelPath(base, rel, label string) (string, error) {
	if rel == "" {
		return "", fmt.Errorf("path must not be empty")
	}
	abs := filepath.Join(base, rel)
	cleanBase := filepath.Clean(base)
	cleanAbs := filepath.Clean(abs)
	if !strings.HasPrefix(cleanAbs, cleanBase+string(filepath.Separator)) && cleanAbs != cleanBase {
		return "", fmt.Errorf("path %q escapes %s directory %q", rel, label, base)
	}
	return abs, nil
}

// buildLinksFromMap converts a map of relative src->dst paths into absolute paths
// validated against srcBase (source dir) and dstBase (library title dir).
func buildLinksFromMap(srcBase, dstBase string, files map[string]string) (map[string]string, error) {
	links := make(map[string]string)
	for srcRel, dstRel := range files {
		srcAbs, err := resolveSourceFile(srcBase, srcRel)
		if err != nil {
			return nil, fmt.Errorf("invalid source path %q: %w", srcRel, err)
		}
		dstAbs, err := resolveLibraryFile(dstBase, dstRel)
		if err != nil {
			return nil, fmt.Errorf("invalid destination path %q: %w", dstRel, err)
		}
		links[srcAbs] = dstAbs
	}
	return links, nil
}

func resolveSourceFile(base, rel string) (string, error) {
	return validateRelPath(base, rel, "source")
}

func resolveLibraryFile(base, rel string) (string, error) {
	return validateRelPath(base, rel, "library")
}

// AddTVSeason finds all video files at the given source-path (a file or directory under SourceDir),
// parses season/episode from each filename, and hardlinks them into LibraryDir
// as {title}/Season N/{title} - S01E01.ext so Jellyfin can find them.
// Files that cannot be parsed for episode info are skipped.
// If files is non-empty, it is used as a map of source->dest paths instead of auto-detecting.
// Each source path must be relative to SourceDir/sourcePath; each dest path must be relative
// to LibraryDir/title.
func (mgr MediaManager) AddTVSeason(sourcePath string, title string, files map[string]string) ([]string, error) {
	srcDir := filepath.Join(mgr.SourceDir, sourcePath)

	if len(files) > 0 {
		dstBase := filepath.Join(mgr.LibraryDir, title)
		links, err := buildLinksFromMap(srcDir, dstBase, files)
		if err != nil {
			return nil, err
		}
		return hardlinkFiles(links)
	}

	videos, err := FindVideoFiles(srcDir)
	if err != nil {
		return nil, err
	}
	if len(videos) == 0 {
		files, listErr := listAllFilesUnder(srcDir)
		if listErr != nil {
			return nil, fmt.Errorf("no video files and could not list source: %w", listErr)
		}
		return nil, &ErrNoVideoFiles{SrcDir: srcDir, Files: files}
	}
	links := make(map[string]string)
	for _, srcPath := range videos {
		base := filepath.Base(srcPath)
		info := GetSeasonEpisode(base, false)
		if info == nil {
			continue
		}
		ext := filepath.Ext(srcPath)
		seasonDir := filepath.Join(mgr.LibraryDir, title, fmt.Sprintf("Season %d", info.Season))
		destPath := filepath.Join(seasonDir, fmt.Sprintf("%s - %s%s", title, info.FormatCode(), ext))
		links[srcPath] = destPath
	}
	return hardlinkFiles(links)
}

// AddMovie finds video file(s) at the given source-path (a file or directory under SourceDir),
// plus audio tracks (.XX.aac, .XX.ac3) and subtitles (.XX.srt) with 2-letter language codes,
// and hardlinks them into LibraryDir. Videos: {title}/{title}{ext} or -part-N for
// multiple. Audio/subs: {title}/{title}.{lang}.{ext} (e.g. title.es.aac, title.en.srt).
// If files is non-empty, it is used as a map of source->dest paths instead of auto-detecting.
// Each source path must be relative to SourceDir/sourcePath; each dest path must be relative
// to LibraryDir/title.
func (mgr MediaManager) AddMovie(sourcePath string, title string, files map[string]string) ([]string, error) {
	srcDir := filepath.Join(mgr.SourceDir, sourcePath)

	if len(files) > 0 {
		dstBase := filepath.Join(mgr.LibraryDir, title)
		links, err := buildLinksFromMap(srcDir, dstBase, files)
		if err != nil {
			return nil, err
		}
		return hardlinkFiles(links)
	}

	srcPath := filepath.Join(mgr.SourceDir, sourcePath)
	info, err := os.Stat(srcPath)
	if err != nil {
		return nil, fmt.Errorf("source path %q: %w", srcPath, err)
	}

	videos, err := FindVideoFiles(srcPath)
	if err != nil {
		return nil, err
	}
	if len(videos) == 0 {
		allFiles, listErr := listAllFilesUnder(srcPath)
		if listErr != nil {
			return nil, fmt.Errorf("no video files and could not list source: %w", listErr)
		}
		return nil, &ErrNoVideoFiles{SrcDir: srcPath, Files: allFiles}
	}

	movieDir := filepath.Join(mgr.LibraryDir, title)
	links := make(map[string]string)
	for i, src := range videos {
		ext := filepath.Ext(src)
		if len(videos) == 1 {
			links[src] = filepath.Join(movieDir, title+ext)
		} else {
			links[src] = filepath.Join(movieDir, fmt.Sprintf("%s-part-%d%s", title, i+1, ext))
		}
	}
	if info.IsDir() {
		extras, err := findMovieExtraTracks(srcPath)
		if err != nil {
			return nil, fmt.Errorf("scanning for audio/subtitles: %w", err)
		}
		for _, t := range extras {
			var base string
			if t.lang == "" {
				base = fmt.Sprintf("%s.%s", title, t.ext)
			} else {
				base = fmt.Sprintf("%s.%s.%s", title, t.lang, t.ext)
			}
			links[t.path] = filepath.Join(movieDir, base)
		}
	}
	return hardlinkFiles(links)
}
