package core

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// RawJpegPair groups a camera RAW file with the JPEG preview produced for the
// same shot. The JPEG is the display primary because Google Photos renders it
// directly; the RAW travels with it so both versions exist in the library.
type RawJpegPair struct {
	RawPath  string
	JpegPath string
}

// rawPhotoExtensions mirrors the RAW extensions already accepted by
// supportedFormats. Pairing is opt-out, so the list must stay in sync with the
// upload filter rather than silently ignoring a supported format.
var rawPhotoExtensions = map[string]bool{
	".cr2": true,
	".cr3": true,
	".nef": true,
	".arw": true,
	".orf": true,
	".raf": true,
	".rw2": true,
	".pef": true,
	".sr2": true,
	".dng": true,
}

func rawJpegCandidateType(path string) string {
	extension := strings.ToLower(filepath.Ext(path))
	if extension == ".jpg" || extension == ".jpeg" {
		return "jpeg"
	}
	if rawPhotoExtensions[extension] {
		return "raw"
	}
	return ""
}

// filenameStemMatchKey returns the directory plus the lower-case basename
// without its extension. Camera RAW and JPEG companions share this key.
func filenameStemMatchKey(path string) string {
	cleanPath := filepath.Clean(path)
	directory := filepath.Dir(cleanPath)
	baseName := filepath.Base(cleanPath)
	stem := strings.ToLower(strings.TrimSuffix(baseName, filepath.Ext(baseName)))
	return filepath.Join(directory, stem)
}

type indexedRawJpegMedia struct {
	path      string
	workIndex int
}

type rawJpegCandidates struct {
	raws  []indexedRawJpegMedia
	jpegs []indexedRawJpegMedia
}

// pairRawJpegWork correlates single-file work items by directory and filename
// stem. It only replaces work items that survived Live Photo classification, so
// a JPEG already consumed as a Live Photo still never becomes a RAW companion.
func pairRawJpegWork(work []UploadWorkItem, options LivePhotoClassificationOptions, warnings []PreflightWarning) ([]UploadWorkItem, []PreflightWarning) {
	candidatesByKey := make(map[string]*rawJpegCandidates)
	for index, item := range work {
		if options.Cancelled != nil && options.Cancelled() {
			return nil, nil
		}
		if item.Kind != UploadWorkSingle || item.Single == nil {
			continue
		}
		switch rawJpegCandidateType(item.Single.Path) {
		case "raw":
			candidates := rawJpegCandidatesFor(candidatesByKey, filenameStemMatchKey(item.Single.Path))
			candidates.raws = append(candidates.raws, indexedRawJpegMedia{path: item.Single.Path, workIndex: index})
		case "jpeg":
			candidates := rawJpegCandidatesFor(candidatesByKey, filenameStemMatchKey(item.Single.Path))
			candidates.jpegs = append(candidates.jpegs, indexedRawJpegMedia{path: item.Single.Path, workIndex: index})
		}
	}

	pairsByWorkIndex := make(map[int]RawJpegPair)
	consumed := make(map[int]bool)
	for _, key := range sortedRawJpegKeys(candidatesByKey) {
		if options.Cancelled != nil && options.Cancelled() {
			return nil, nil
		}
		candidates := candidatesByKey[key]
		if len(candidates.raws) == 1 && len(candidates.jpegs) == 1 {
			raw := candidates.raws[0]
			jpeg := candidates.jpegs[0]
			pairIndex := min(raw.workIndex, jpeg.workIndex)
			pairsByWorkIndex[pairIndex] = RawJpegPair{RawPath: raw.path, JpegPath: jpeg.path}
			consumed[raw.workIndex] = true
			consumed[jpeg.workIndex] = true
			continue
		}
		if len(candidates.raws) > 0 && len(candidates.jpegs) > 0 {
			warnings = append(warnings, PreflightWarning{
				Paths:   rawJpegCandidatePaths(candidates),
				Code:    "ambiguous-raw-jpeg-pair",
				Message: fmt.Sprintf("multiple RAW or JPEG candidates share one filename stem; %d file(s) will upload separately", len(candidates.raws)+len(candidates.jpegs)),
			})
		}
	}

	pairedWork := make([]UploadWorkItem, 0, len(work))
	for index, item := range work {
		if pair, ok := pairsByWorkIndex[index]; ok {
			pair := pair
			pairedWork = append(pairedWork, UploadWorkItem{Kind: UploadWorkRawJpeg, RawJpeg: &pair})
			continue
		}
		if consumed[index] {
			continue
		}
		pairedWork = append(pairedWork, item)
	}
	return pairedWork, warnings
}

func rawJpegCandidatesFor(candidatesByKey map[string]*rawJpegCandidates, key string) *rawJpegCandidates {
	candidates := candidatesByKey[key]
	if candidates == nil {
		candidates = &rawJpegCandidates{}
		candidatesByKey[key] = candidates
	}
	return candidates
}

func sortedRawJpegKeys(candidatesByKey map[string]*rawJpegCandidates) []string {
	keys := make([]string, 0, len(candidatesByKey))
	for key := range candidatesByKey {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(left, right int) bool {
		return rawJpegFirstIndex(candidatesByKey[keys[left]]) < rawJpegFirstIndex(candidatesByKey[keys[right]])
	})
	return keys
}

func rawJpegFirstIndex(candidates *rawJpegCandidates) int {
	first := int(^uint(0) >> 1)
	for _, raw := range candidates.raws {
		first = min(first, raw.workIndex)
	}
	for _, jpeg := range candidates.jpegs {
		first = min(first, jpeg.workIndex)
	}
	return first
}

func rawJpegCandidatePaths(candidates *rawJpegCandidates) []string {
	paths := make([]string, 0, len(candidates.raws)+len(candidates.jpegs))
	for _, raw := range candidates.raws {
		paths = append(paths, raw.path)
	}
	for _, jpeg := range candidates.jpegs {
		paths = append(paths, jpeg.path)
	}
	return paths
}
