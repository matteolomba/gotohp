package core

import (
	"path/filepath"
)

// albumDirectoryAtLevel walks up from the file's parent directory. Level 0 is
// the directory that directly contains the file; level 1 is its parent, and so
// on. The walk stops at the filesystem root.
func albumDirectoryAtLevel(filePath string, level int) string {
	directory := filepath.Dir(filepath.Clean(filePath))
	if level < 0 {
		level = 0
	}
	for range level {
		parent := filepath.Dir(directory)
		if parent == directory {
			break
		}
		directory = parent
	}
	return directory
}

func albumNameForDirectory(directory string) string {
	name := filepath.Base(directory)
	if name == "" || name == "." || name == string(filepath.Separator) {
		return "Uploads"
	}
	return name
}

func groupUploadsByAlbumDirectory(uploads map[string]string, folderLevel int) map[string][]string {
	mediaKeysByDir := make(map[string][]string)
	for filePath, mediaKey := range uploads {
		directory := albumDirectoryAtLevel(filePath, folderLevel)
		mediaKeysByDir[directory] = append(mediaKeysByDir[directory], mediaKey)
	}
	return mediaKeysByDir
}
