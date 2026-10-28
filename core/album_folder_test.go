package core

import (
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

func TestAlbumDirectoryAtLevel(t *testing.T) {
	root := t.TempDir()
	filePath := filepath.Join(root, "Trip", "Day1", "IMG_0001.JPG")

	cases := []struct {
		level int
		want  string
	}{
		{level: 0, want: filepath.Join(root, "Trip", "Day1")},
		{level: 1, want: filepath.Join(root, "Trip")},
		{level: 2, want: root},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("level_%d", tc.level), func(t *testing.T) {
			if got := albumDirectoryAtLevel(filePath, tc.level); got != tc.want {
				t.Fatalf("albumDirectoryAtLevel(level=%d) = %q, want %q", tc.level, got, tc.want)
			}
		})
	}
}

func TestAlbumDirectoryAtLevelClampsAtRoot(t *testing.T) {
	root := t.TempDir()
	filePath := filepath.Join(root, "IMG_0001.JPG")

	got := albumDirectoryAtLevel(filePath, 1000)
	if filepath.Dir(got) != got {
		t.Fatalf("albumDirectoryAtLevel did not stop at filesystem root: %q", got)
	}
	if albumNameForDirectory(got) != "Uploads" {
		t.Fatalf("root album name = %q, want Uploads", albumNameForDirectory(got))
	}
}

func TestAlbumDirectoryAtLevelRejectsNegativeValues(t *testing.T) {
	root := t.TempDir()
	filePath := filepath.Join(root, "Trip", "IMG_0001.JPG")
	want := filepath.Join(root, "Trip")

	if got := albumDirectoryAtLevel(filePath, -3); got != want {
		t.Fatalf("negative level = %q, want %q", got, want)
	}
}

func TestGroupUploadsByAlbumDirectoryUsesRequestedLevel(t *testing.T) {
	root := t.TempDir()
	day1 := filepath.Join(root, "Trip", "Day1", "IMG_0001.JPG")
	day2 := filepath.Join(root, "Trip", "Day2", "IMG_0002.JPG")
	uploads := map[string]string{day1: "key-1", day2: "key-2"}

	groups := groupUploadsByAlbumDirectory(uploads, 1)
	if len(groups) != 1 {
		t.Fatalf("groups = %+v, want one album", groups)
	}
	albumDir := filepath.Join(root, "Trip")
	keys := groups[albumDir]
	sort.Strings(keys)
	if !reflect.DeepEqual(keys, []string{"key-1", "key-2"}) {
		t.Fatalf("album %q keys = %v, want [key-1 key-2]", albumDir, keys)
	}
}

func TestGroupUploadsByAlbumDirectoryDefaultsToFileDirectory(t *testing.T) {
	root := t.TempDir()
	day1 := filepath.Join(root, "Trip", "Day1", "IMG_0001.JPG")
	day2 := filepath.Join(root, "Trip", "Day2", "IMG_0002.JPG")
	uploads := map[string]string{day1: "key-1", day2: "key-2"}

	groups := groupUploadsByAlbumDirectory(uploads, 0)
	if len(groups) != 2 {
		t.Fatalf("groups = %+v, want two albums", groups)
	}
	if got := groups[filepath.Join(root, "Trip", "Day1")]; !reflect.DeepEqual(got, []string{"key-1"}) {
		t.Fatalf("Day1 keys = %v, want [key-1]", got)
	}
	if got := groups[filepath.Join(root, "Trip", "Day2")]; !reflect.DeepEqual(got, []string{"key-2"}) {
		t.Fatalf("Day2 keys = %v, want [key-2]", got)
	}
}
