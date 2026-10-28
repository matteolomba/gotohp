package core

import (
	"path/filepath"
	"testing"
)

type fakeLivePhotoMetadataReader struct {
	photoIdentifiers map[string]string
	videoMetadata    map[string]LivePhotoMetadata
}

func (f fakeLivePhotoMetadataReader) PhotoContentIdentifier(path string) (string, error) {
	if identifier, ok := f.photoIdentifiers[path]; ok {
		return identifier, nil
	}
	return "", ErrContentIdentifierMissing
}

func (f fakeLivePhotoMetadataReader) VideoLivePhotoMetadata(path string) (LivePhotoMetadata, error) {
	if metadata, ok := f.videoMetadata[path]; ok {
		return metadata, nil
	}
	return LivePhotoMetadata{}, ErrContentIdentifierMissing
}

func TestClassifyUploadWorkPairsRawJpegByFilenameStem(t *testing.T) {
	rawPath := filepath.Join("photos", "IMG_0001.NEF")
	jpegPath := filepath.Join("photos", "IMG_0001.JPG")
	loosePath := filepath.Join("photos", "IMG_0002.jpg")

	work, warnings := ClassifyUploadWork(
		[]string{rawPath, jpegPath, loosePath},
		LivePhotoClassificationOptions{PairRawJpeg: true},
		nil,
	)

	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %+v", warnings)
	}
	if len(work) != 2 {
		t.Fatalf("work items = %d, want 2: %+v", len(work), work)
	}
	if work[0].Kind != UploadWorkRawJpeg || work[0].RawJpeg == nil {
		t.Fatalf("first item = %+v, want raw-jpeg pair", work[0])
	}
	if work[0].RawJpeg.RawPath != rawPath || work[0].RawJpeg.JpegPath != jpegPath {
		t.Fatalf("pair = %+v, want raw=%q jpeg=%q", *work[0].RawJpeg, rawPath, jpegPath)
	}
	if work[1].Kind != UploadWorkSingle || work[1].Single == nil || work[1].Single.Path != loosePath {
		t.Fatalf("second item = %+v, want single %q", work[1], loosePath)
	}
}

func TestClassifyUploadWorkRawJpegRequiresSameDirectory(t *testing.T) {
	rawPath := filepath.Join("raw", "IMG_0001.NEF")
	jpegPath := filepath.Join("jpeg", "IMG_0001.JPG")

	work, warnings := ClassifyUploadWork(
		[]string{rawPath, jpegPath},
		LivePhotoClassificationOptions{PairRawJpeg: true},
		nil,
	)

	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %+v", warnings)
	}
	if len(work) != 2 {
		t.Fatalf("work items = %d, want 2: %+v", len(work), work)
	}
	for _, item := range work {
		if item.Kind != UploadWorkSingle {
			t.Fatalf("item = %+v, want single upload", item)
		}
	}
}

func TestClassifyUploadWorkRawJpegAmbiguousCandidatesStaySingle(t *testing.T) {
	nefPath := filepath.Join("photos", "IMG_0001.NEF")
	cr2Path := filepath.Join("photos", "IMG_0001.CR2")
	jpegPath := filepath.Join("photos", "IMG_0001.JPG")

	work, warnings := ClassifyUploadWork(
		[]string{nefPath, cr2Path, jpegPath},
		LivePhotoClassificationOptions{PairRawJpeg: true},
		nil,
	)

	if len(warnings) != 1 || warnings[0].Code != "ambiguous-raw-jpeg-pair" {
		t.Fatalf("warnings = %+v, want one ambiguous-raw-jpeg-pair", warnings)
	}
	if len(work) != 3 {
		t.Fatalf("work items = %d, want 3 singles: %+v", len(work), work)
	}
	for _, item := range work {
		if item.Kind != UploadWorkSingle {
			t.Fatalf("item = %+v, want single upload", item)
		}
	}
}

func TestClassifyUploadWorkRawJpegDisabledKeepsSingles(t *testing.T) {
	rawPath := filepath.Join("photos", "IMG_0001.NEF")
	jpegPath := filepath.Join("photos", "IMG_0001.JPG")

	work, warnings := ClassifyUploadWork(
		[]string{rawPath, jpegPath},
		LivePhotoClassificationOptions{PairRawJpeg: false},
		nil,
	)

	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %+v", warnings)
	}
	if len(work) != 2 {
		t.Fatalf("work items = %d, want 2 singles: %+v", len(work), work)
	}
	for _, item := range work {
		if item.Kind != UploadWorkSingle {
			t.Fatalf("item = %+v, want single upload", item)
		}
	}
}

func TestClassifyUploadWorkLivePhotoConsumesJpegBeforeRawPairing(t *testing.T) {
	jpegPath := filepath.Join("photos", "IMG_0001.JPG")
	movPath := filepath.Join("photos", "IMG_0001.MOV")
	rawPath := filepath.Join("photos", "IMG_0001.NEF")
	reader := fakeLivePhotoMetadataReader{
		photoIdentifiers: map[string]string{jpegPath: "123e4567-e89b-12d3-a456-426614174000"},
		videoMetadata: map[string]LivePhotoMetadata{
			movPath: {ContentIdentifier: "123e4567-e89b-12d3-a456-426614174000", HasStillImageTime: true},
		},
	}

	work, warnings := ClassifyUploadWork(
		[]string{jpegPath, movPath, rawPath},
		LivePhotoClassificationOptions{Enabled: true, PairRawJpeg: true, SkipIncomplete: true},
		reader,
	)

	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %+v", warnings)
	}
	if len(work) != 2 {
		t.Fatalf("work items = %d, want Live Photo pair and RAW single: %+v", len(work), work)
	}
	if work[0].Kind != UploadWorkLivePhoto || work[0].LivePhoto == nil {
		t.Fatalf("first item = %+v, want Live Photo pair", work[0])
	}
	if work[1].Kind != UploadWorkSingle || work[1].Single == nil || work[1].Single.Path != rawPath {
		t.Fatalf("second item = %+v, want single %q", work[1], rawPath)
	}
}

func TestRawJpegWorkPathsUseJpegAsPrimary(t *testing.T) {
	pair := RawJpegPair{RawPath: filepath.Join("photos", "IMG_0001.NEF"), JpegPath: filepath.Join("photos", "IMG_0001.JPG")}
	item := UploadWorkItem{Kind: UploadWorkRawJpeg, RawJpeg: &pair}

	paths := uploadWorkPaths(item)
	if len(paths) != 2 || paths[0] != pair.JpegPath || paths[1] != pair.RawPath {
		t.Fatalf("paths = %v, want JPEG then RAW", paths)
	}
	if primary := uploadWorkPrimaryPath(item); primary != pair.JpegPath {
		t.Fatalf("primary = %q, want JPEG path", primary)
	}
}

func TestClassifyUploadWorkRawJpegSupportsSupportedRawExtensions(t *testing.T) {
	for _, extension := range []string{".nef", ".dng", ".cr3", ".arw"} {
		t.Run(extension, func(t *testing.T) {
			rawPath := filepath.Join("photos", "IMG_0001"+extension)
			jpegPath := filepath.Join("photos", "IMG_0001.jpeg")

			work, warnings := ClassifyUploadWork(
				[]string{rawPath, jpegPath},
				LivePhotoClassificationOptions{PairRawJpeg: true},
				nil,
			)

			if len(warnings) != 0 {
				t.Fatalf("unexpected warnings: %+v", warnings)
			}
			if len(work) != 1 || work[0].Kind != UploadWorkRawJpeg {
				t.Fatalf("work = %+v, want one raw-jpeg pair", work)
			}
		})
	}
}
