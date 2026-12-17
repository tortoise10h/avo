package ui

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	defaultFileWalkDepth   = 4
	defaultFileWalkMaxItem = 1500
	defaultMaxPickerRows   = 5
)

var errWalkLimitReached = errors.New("file walk limit reached")

var ignoredWalkDirs = map[string]struct{}{
	".git":         {},
	".hg":          {},
	".svn":         {},
	".idea":        {},
	".vscode":      {},
	".venv":        {},
	".next":        {},
	"node_modules": {},
	"vendor":       {},
	"__pycache__":  {},
	"target":       {},
	"dist":         {},
	"build":        {},
}

// fileEntry represents one selectable local file or directory in the inline file picker.
type fileEntry struct {
	Path      string
	Name      string
	Depth     int
	IsDir     bool
	Size      int64
	SizeLabel string
}

// fileLoader abstracts local filesystem discovery so tests can inject a fixture directory.
type fileLoader func(root string) []fileEntry

func defaultFileLoader(root string) []fileEntry {
	if root == "" {
		root = "."
	}
	return discoverFiles(root, defaultFileWalkDepth, defaultFileWalkMaxItem)
}

// discoverFiles walks root up to maxDepth and maxEntries, returning files and
// directories formatted with "./" relative prefixes (trailing "/" for dirs).
func discoverFiles(root string, maxDepth int, maxEntries int) []fileEntry {
	if root == "" {
		root = "."
	}
	if maxDepth < 0 {
		maxDepth = defaultFileWalkDepth
	}
	if maxEntries <= 0 {
		maxEntries = defaultFileWalkMaxItem
	}

	entries := make([]fileEntry, 0, 64)
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		rel, relErr := filepath.Rel(root, p)
		if relErr != nil || rel == "." {
			return nil
		}

		slashRel := filepath.ToSlash(rel)
		depth := strings.Count(slashRel, "/")
		name := d.Name()

		if d.IsDir() {
			if _, skip := ignoredWalkDirs[name]; skip {
				return filepath.SkipDir
			}
			entries = append(entries, fileEntry{
				Path:      "./" + slashRel + "/",
				Name:      name,
				Depth:     depth,
				IsDir:     true,
				SizeLabel: "dir",
			})
			if len(entries) >= maxEntries {
				return errWalkLimitReached
			}
			if depth >= maxDepth {
				return filepath.SkipDir
			}
			return nil
		}

		var size int64
		if info, infoErr := d.Info(); infoErr == nil {
			size = info.Size()
		}
		entries = append(entries, fileEntry{
			Path:      "./" + slashRel,
			Name:      name,
			Depth:     depth,
			IsDir:     false,
			Size:      size,
			SizeLabel: formatFileSize(size),
		})
		if len(entries) >= maxEntries {
			return errWalkLimitReached
		}
		return nil
	})

	slices.SortFunc(entries, func(a, b fileEntry) int {
		if a.Depth != b.Depth {
			return a.Depth - b.Depth
		}
		return strings.Compare(a.Path, b.Path)
	})

	return entries
}

// filterFileEntries fuzzy-filters file/directory entries by query.
// When query targets an explicit absolute, home ("~/"), or parent ("../") path,
// it lists entries from that target directory on demand.
func filterFileEntries(entries []fileEntry, query string) []fileEntry {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return entries
	}

	if extEntries, baseQuery, ok := listExternalPathEntries(trimmed); ok {
		if baseQuery == "" {
			return extEntries
		}
		return scoreFileEntries(extEntries, []string{baseQuery})
	}

	terms := strings.Fields(trimmed)
	return scoreFileEntries(entries, terms)
}

func scoreFileEntries(entries []fileEntry, terms []string) []fileEntry {
	type scoredFile struct {
		entry fileEntry
		score int
	}

	const weightBaseName = 80
	scored := make([]scoredFile, 0, len(entries))

	for _, e := range entries {
		normPath := strings.TrimPrefix(e.Path, "./")
		total := 0
		matchedAll := true

		for _, term := range terms {
			best := -1
			if s, ok := fuzzyScore(term, e.Name); ok {
				if cand := s + weightBaseName; cand > best {
					best = cand
				}
			}
			if s, ok := fuzzyScore(term, normPath); ok && s > best {
				best = s
			}
			if best < 0 {
				matchedAll = false
				break
			}
			total += best
		}

		if !matchedAll {
			continue
		}

		// Slight preference for shallower entries when match quality is equal.
		if bonus := 10 - e.Depth*2; bonus > 0 {
			total += bonus
		}
		scored = append(scored, scoredFile{entry: e, score: total})
	}

	slices.SortStableFunc(scored, func(a, b scoredFile) int {
		if a.score != b.score {
			if a.score > b.score {
				return -1
			}
			return 1
		}
		if a.entry.Depth != b.entry.Depth {
			return a.entry.Depth - b.entry.Depth
		}
		return strings.Compare(a.entry.Path, b.entry.Path)
	})

	out := make([]fileEntry, len(scored))
	for i, s := range scored {
		out[i] = s.entry
	}
	return out
}

// listExternalPathEntries handles explicit "/", "~/", or "../" path queries by
// reading one directory level directly so users can pick files outside cwd.
func listExternalPathEntries(query string) ([]fileEntry, string, bool) {
	if !strings.HasPrefix(query, "/") && !strings.HasPrefix(query, "~/") && !strings.HasPrefix(query, "../") {
		return nil, "", false
	}

	displayPrefix := ""
	fsQuery := query
	if strings.HasPrefix(query, "~/") {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return nil, "", true
		}
		displayPrefix = "~/"
		fsQuery = filepath.Join(home, strings.TrimPrefix(query, "~/"))
		if strings.HasSuffix(query, "/") {
			fsQuery += string(filepath.Separator)
		}
	}

	var dir, baseQuery string
	if strings.HasSuffix(query, "/") {
		dir = fsQuery
		baseQuery = ""
	} else {
		dir = filepath.Dir(fsQuery)
		baseQuery = filepath.Base(fsQuery)
	}

	dirEntries, err := os.ReadDir(dir)
	if err != nil {
		return nil, baseQuery, true
	}

	// Build display directory prefix matching what the user typed.
	var displayDir string
	switch {
	case displayPrefix == "~/":
		if strings.HasSuffix(query, "/") {
			displayDir = query
		} else {
			idx := strings.LastIndex(query, "/")
			displayDir = query[:idx+1]
		}
	case strings.HasSuffix(query, "/"):
		displayDir = query
	default:
		idx := strings.LastIndex(query, "/")
		if idx >= 0 {
			displayDir = query[:idx+1]
		}
	}

	out := make([]fileEntry, 0, len(dirEntries))
	for _, d := range dirEntries {
		name := d.Name()
		// Skip dotfiles unless the user explicitly typed a dot prefix.
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(baseQuery, ".") {
			continue
		}
		if d.IsDir() {
			out = append(out, fileEntry{
				Path:      displayDir + name + "/",
				Name:      name,
				IsDir:     true,
				SizeLabel: "dir",
			})
			continue
		}
		var size int64
		if info, infoErr := d.Info(); infoErr == nil {
			size = info.Size()
		}
		out = append(out, fileEntry{
			Path:      displayDir + name,
			Name:      name,
			IsDir:     false,
			Size:      size,
			SizeLabel: formatFileSize(size),
		})
	}

	slices.SortFunc(out, func(a, b fileEntry) int {
		return strings.Compare(a.Path, b.Path)
	})

	return out, baseQuery, true
}

func formatFileSize(size int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case size < kb:
		return fmt.Sprintf("%d B", size)
	case size < mb:
		return fmt.Sprintf("%.1f KB", float64(size)/kb)
	case size < gb:
		return fmt.Sprintf("%.1f MB", float64(size)/mb)
	default:
		return fmt.Sprintf("%.1f GB", float64(size)/gb)
	}
}
