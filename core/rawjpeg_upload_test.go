package core

import (
	"context"
	"crypto/sha1"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"app/generated"

	"google.golang.org/protobuf/encoding/protowire"
)

type fakeRawJpegCommit struct {
	fileName  string
	timestamp int64
}

type fakeRawJpegAPI struct {
	remote       map[string]string
	uploads      []string
	commits      []fakeRawJpegCommit
	failCommitAt int
}

func (f *fakeRawJpegAPI) FindRemoteMediaByHash(hash []byte) (string, error) {
	return f.remote[string(hash)], nil
}

func (f *fakeRawJpegAPI) GetUploadToken(sha1Hash string, fileSize int64) (string, error) {
	return "upload-token", nil
}

func (f *fakeRawJpegAPI) UploadFileWithProgress(ctx context.Context, filePath string, uploadToken string, onProgress UploadProgressCallback) (ScottyFinalizeToken, error) {
	f.uploads = append(f.uploads, filePath)
	if onProgress != nil {
		info, err := os.Stat(filePath)
		if err != nil {
			return ScottyFinalizeToken{}, err
		}
		onProgress(info.Size(), info.Size(), 1)
	}
	return newTestFinalizeToken()
}

func (f *fakeRawJpegAPI) CommitUpload(commitToken *generated.CommitToken, fileName string, sha1Hash []byte, uploadTimestamp int64) (string, error) {
	f.commits = append(f.commits, fakeRawJpegCommit{fileName: fileName, timestamp: uploadTimestamp})
	if f.failCommitAt == len(f.commits) {
		return "", errors.New("commit failed")
	}
	return "key-" + fileName, nil
}

func newTestFinalizeToken() (ScottyFinalizeToken, error) {
	var raw []byte
	raw = protowire.AppendTag(raw, 1, protowire.VarintType)
	raw = protowire.AppendVarint(raw, scottyFinalizeTokenVersion)
	raw = protowire.AppendTag(raw, 2, protowire.BytesType)
	raw = protowire.AppendBytes(raw, []byte("opaque"))
	return ParseScottyFinalizeToken(raw)
}

func writeRawJpegTestFile(t *testing.T, directory, name, contents string) string {
	t.Helper()
	path := filepath.Join(directory, name)
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

func rawJpegTestSHA1(t *testing.T, path string) []byte {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	sum := sha1.Sum(contents)
	return sum[:]
}

type recordingRawJpegReporter struct {
	NopReporter
	statuses []ThreadStatus
	deltas   []int64
}

func (r *recordingRawJpegReporter) ThreadStatus(status ThreadStatus) {
	r.statuses = append(r.statuses, status)
}

func (r *recordingRawJpegReporter) TotalBytesDelta(delta int64) {
	r.deltas = append(r.deltas, delta)
}

func TestUploadRawJpegPairUploadsBothAndDeletes(t *testing.T) {
	directory := t.TempDir()
	jpegPath := writeRawJpegTestFile(t, directory, "IMG_0001.JPG", "jpeg-bytes")
	rawPath := writeRawJpegTestFile(t, directory, "IMG_0001.NEF", "raw-bytes")
	api := &fakeRawJpegAPI{}
	reporter := &recordingRawJpegReporter{}

	mediaKey, skipped, err := uploadRawJpegPair(
		context.Background(),
		api,
		RawJpegPair{RawPath: rawPath, JpegPath: jpegPath},
		UploadOptions{DeleteFromHost: true},
		1,
		reporter,
	)
	if err != nil {
		t.Fatalf("uploadRawJpegPair: %v", err)
	}
	if skipped {
		t.Fatal("pair was skipped, want upload")
	}
	if mediaKey != "key-IMG_0001.JPG" {
		t.Fatalf("media key = %q, want JPEG key", mediaKey)
	}
	if len(api.uploads) != 2 || api.uploads[0] != jpegPath || api.uploads[1] != rawPath {
		t.Fatalf("uploads = %v, want JPEG then RAW", api.uploads)
	}
	if len(api.commits) != 2 || api.commits[0].fileName != "IMG_0001.JPG" || api.commits[1].fileName != "IMG_0001.NEF" {
		t.Fatalf("commits = %+v, want JPEG then RAW", api.commits)
	}
	if api.commits[0].timestamp != api.commits[1].timestamp {
		t.Fatalf("timestamps differ: %d vs %d", api.commits[0].timestamp, api.commits[1].timestamp)
	}
	totalBytes := int64(len("jpeg-bytes") + len("raw-bytes"))
	var lastUpload ThreadStatus
	for _, status := range reporter.statuses {
		if status.Status == "uploading" {
			lastUpload = status
		}
	}
	if lastUpload.BytesTotal != totalBytes || lastUpload.BytesUploaded != totalBytes {
		t.Fatalf("pair progress = %d/%d, want %d/%d", lastUpload.BytesUploaded, lastUpload.BytesTotal, totalBytes, totalBytes)
	}
	for _, path := range []string{jpegPath, rawPath} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s still exists after upload with delete-from-host", path)
		}
	}
}

func TestUploadRawJpegPairSkipsWhenBothExistRemotely(t *testing.T) {
	directory := t.TempDir()
	jpegPath := writeRawJpegTestFile(t, directory, "IMG_0001.JPG", "jpeg-bytes")
	rawPath := writeRawJpegTestFile(t, directory, "IMG_0001.NEF", "raw-bytes")
	api := &fakeRawJpegAPI{remote: map[string]string{
		string(rawJpegTestSHA1(t, jpegPath)): "remote-jpeg",
		string(rawJpegTestSHA1(t, rawPath)):  "remote-raw",
	}}

	mediaKey, skipped, err := uploadRawJpegPair(
		context.Background(),
		api,
		RawJpegPair{RawPath: rawPath, JpegPath: jpegPath},
		UploadOptions{},
		1,
		NopReporter{},
	)
	if err != nil {
		t.Fatalf("uploadRawJpegPair: %v", err)
	}
	if !skipped {
		t.Fatal("pair was not skipped, want skip")
	}
	if mediaKey != "" {
		t.Fatalf("media key = %q, want empty", mediaKey)
	}
	if len(api.uploads) != 0 || len(api.commits) != 0 {
		t.Fatalf("uploaded %v / committed %+v, want none", api.uploads, api.commits)
	}
}

func TestUploadRawJpegPairUploadsOnlyMissingComponent(t *testing.T) {
	directory := t.TempDir()
	jpegPath := writeRawJpegTestFile(t, directory, "IMG_0001.JPG", "jpeg-bytes")
	rawPath := writeRawJpegTestFile(t, directory, "IMG_0001.NEF", "raw-bytes")
	api := &fakeRawJpegAPI{remote: map[string]string{
		string(rawJpegTestSHA1(t, jpegPath)): "remote-jpeg",
	}}
	reporter := &recordingRawJpegReporter{}

	mediaKey, skipped, err := uploadRawJpegPair(
		context.Background(),
		api,
		RawJpegPair{RawPath: rawPath, JpegPath: jpegPath},
		UploadOptions{},
		1,
		reporter,
	)
	if err != nil {
		t.Fatalf("uploadRawJpegPair: %v", err)
	}
	if skipped {
		t.Fatal("pair was skipped, want RAW upload")
	}
	if mediaKey != "remote-jpeg" {
		t.Fatalf("media key = %q, want existing JPEG key", mediaKey)
	}
	if len(api.uploads) != 1 || api.uploads[0] != rawPath {
		t.Fatalf("uploads = %v, want only RAW", api.uploads)
	}
	if len(api.commits) != 1 || api.commits[0].fileName != "IMG_0001.NEF" {
		t.Fatalf("commits = %+v, want only RAW", api.commits)
	}
	if len(reporter.deltas) != 1 || reporter.deltas[0] != -int64(len("jpeg-bytes")) {
		t.Fatalf("byte deltas = %v, want one -JPEG size", reporter.deltas)
	}
}

func TestUploadRawJpegPairKeepsBothFilesWhenRawCommitFails(t *testing.T) {
	directory := t.TempDir()
	jpegPath := writeRawJpegTestFile(t, directory, "IMG_0001.JPG", "jpeg-bytes")
	rawPath := writeRawJpegTestFile(t, directory, "IMG_0001.NEF", "raw-bytes")
	api := &fakeRawJpegAPI{failCommitAt: 2}

	mediaKey, skipped, err := uploadRawJpegPair(
		context.Background(),
		api,
		RawJpegPair{RawPath: rawPath, JpegPath: jpegPath},
		UploadOptions{DeleteFromHost: true},
		1,
		NopReporter{},
	)
	if err == nil {
		t.Fatal("expected RAW commit failure")
	}
	if skipped {
		t.Fatal("pair was skipped on failure")
	}
	if mediaKey != "" {
		t.Fatalf("media key = %q, want empty on failure", mediaKey)
	}
	for _, path := range []string{jpegPath, rawPath} {
		if _, statErr := os.Stat(path); statErr != nil {
			t.Fatalf("%s was deleted despite pair failure: %v", path, statErr)
		}
	}
}

func TestUploadRawJpegPairUsesFilenameTimestampForBoth(t *testing.T) {
	directory := t.TempDir()
	jpegPath := writeRawJpegTestFile(t, directory, "20240709_182027.JPG", "jpeg-bytes")
	rawPath := writeRawJpegTestFile(t, directory, "20240709_182027.NEF", "raw-bytes")
	parsed, ok := parseTimestampFromFilename(jpegPath)
	if !ok {
		t.Fatal("test filename did not parse")
	}
	api := &fakeRawJpegAPI{}

	if _, _, err := uploadRawJpegPair(
		context.Background(),
		api,
		RawJpegPair{RawPath: rawPath, JpegPath: jpegPath},
		UploadOptions{SetDateFromFilename: true},
		1,
		NopReporter{},
	); err != nil {
		t.Fatalf("uploadRawJpegPair: %v", err)
	}

	for index, commit := range api.commits {
		if commit.timestamp != parsed.Unix() {
			t.Fatalf("commit %d timestamp = %d, want %d", index, commit.timestamp, parsed.Unix())
		}
	}
	if len(api.commits) != 2 {
		t.Fatalf("commits = %d, want 2 (%s)", len(api.commits), fmt.Sprint(api.commits))
	}
}
