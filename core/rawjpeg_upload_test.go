package core

import (
	"bytes"
	"context"
	"crypto/sha1"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	"app/generated"
)

type fakeRawJpegAPI struct {
	remote           map[string]string
	uploads          []string
	pairCommits      []RawJpegCreateRequest
	singleCommits    []MediaItemCreateRequest
	reconcileCommits []RawJpegReconcileRequest
	failPairCommit   bool
	failSingleCommit bool
	pairCommitErr    error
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

func (f *fakeRawJpegAPI) CommitMediaItem(input MediaItemCreateRequest) (string, error) {
	f.singleCommits = append(f.singleCommits, input)
	if f.failSingleCommit {
		return "", errors.New("commit failed")
	}
	return "key-" + input.FileName, nil
}

func (f *fakeRawJpegAPI) CommitRawJpeg(input RawJpegCreateRequest) (string, error) {
	f.pairCommits = append(f.pairCommits, input)
	if f.pairCommitErr != nil {
		return "", f.pairCommitErr
	}
	if f.failPairCommit {
		return "", errors.New("commit failed")
	}
	return "key-" + input.JpegFileName, nil
}

func (f *fakeRawJpegAPI) CommitRawJpegReconcile(input RawJpegReconcileRequest) (string, error) {
	f.reconcileCommits = append(f.reconcileCommits, input)
	if f.failPairCommit {
		return "", errors.New("commit failed")
	}
	return "key-" + input.RawFileName, nil
}

func newTestFinalizeToken() (ScottyFinalizeToken, error) {
	var raw []byte
	raw = protowire.AppendTag(raw, 1, protowire.VarintType)
	raw = protowire.AppendVarint(raw, scottyFinalizeTokenVersion)
	raw = protowire.AppendTag(raw, 2, protowire.BytesType)
	raw = protowire.AppendBytes(raw, []byte("opaque"))
	return ParseScottyFinalizeToken(raw)
}

func testRawJpegPolicy() LivePhotoCommitPolicy {
	return LivePhotoCommitPolicy{
		StoragePolicy: 3,
		UploadQuality: 1,
		UploadDeviceInfo: UploadDeviceInfo{
			Model:             "Pixel XL",
			Make:              "Google",
			AndroidAPIVersion: 28,
		},
	}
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
		testRawJpegPolicy(),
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
	if len(api.pairCommits) != 1 {
		t.Fatalf("pair commits = %d, want 1", len(api.pairCommits))
	}
	pairCommit := api.pairCommits[0]
	if pairCommit.JpegFileName != "IMG_0001.JPG" || pairCommit.RawFileName != "IMG_0001.NEF" {
		t.Fatalf("pair commit names = %q / %q, want JPEG / RAW", pairCommit.JpegFileName, pairCommit.RawFileName)
	}
	if len(api.singleCommits) != 0 {
		t.Fatalf("single commits = %+v, want none", api.singleCommits)
	}
	if pairCommit.CapturedAt.IsZero() {
		t.Fatal("pair commit capture time is zero")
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
	if len(lastUpload.Components) != 2 {
		t.Fatalf("components = %+v, want 2", lastUpload.Components)
	}
	if lastUpload.Components[0].Status != "completed" || lastUpload.Components[1].Status != "uploading" {
		t.Fatalf("component statuses = %q / %q, want completed / uploading", lastUpload.Components[0].Status, lastUpload.Components[1].Status)
	}
	var lastFinalizing ThreadStatus
	for _, status := range reporter.statuses {
		if status.Status == "finalizing" {
			lastFinalizing = status
		}
	}
	if len(lastFinalizing.Components) != 2 || lastFinalizing.Components[0].Status != "completed" || lastFinalizing.Components[1].Status != "completed" {
		t.Fatalf("finalizing components = %+v, want both completed", lastFinalizing.Components)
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
		testRawJpegPolicy(),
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
	if len(api.uploads) != 0 || len(api.pairCommits) != 0 || len(api.singleCommits) != 0 {
		t.Fatalf("uploaded %v / pair commits %+v / single commits %+v, want none", api.uploads, api.pairCommits, api.singleCommits)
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
		testRawJpegPolicy(),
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
	if len(api.singleCommits) != 1 || api.singleCommits[0].FileName != "IMG_0001.NEF" {
		t.Fatalf("single commits = %+v, want only RAW", api.singleCommits)
	}
	if len(api.pairCommits) != 0 {
		t.Fatalf("pair commits = %+v, want none", api.pairCommits)
	}
	if len(api.reconcileCommits) != 0 {
		t.Fatalf("reconcile commits = %+v, want none", api.reconcileCommits)
	}
	if len(reporter.deltas) != 1 || reporter.deltas[0] != -int64(len("jpeg-bytes")) {
		t.Fatalf("byte deltas = %v, want one -JPEG size", reporter.deltas)
	}
	var lastUpload ThreadStatus
	for _, status := range reporter.statuses {
		if status.Status == "uploading" {
			lastUpload = status
		}
	}
	if len(lastUpload.Components) != 2 || lastUpload.Components[0].Status != "skipped" || lastUpload.Components[1].Status != "uploading" {
		t.Fatalf("components = %+v, want skipped JPEG and uploading RAW", lastUpload.Components)
	}
}

func TestUploadRawJpegPairReconcilesExistingJpeg(t *testing.T) {
	directory := t.TempDir()
	jpegPath := writeRawJpegTestFile(t, directory, "IMG_0001.JPG", "jpeg-bytes")
	rawPath := writeRawJpegTestFile(t, directory, "IMG_0001.NEF", "raw-bytes")
	api := &fakeRawJpegAPI{remote: map[string]string{
		string(rawJpegTestSHA1(t, jpegPath)): "remote-jpeg",
	}}

	mediaKey, skipped, err := uploadRawJpegPair(
		context.Background(),
		api,
		RawJpegPair{RawPath: rawPath, JpegPath: jpegPath},
		testRawJpegPolicy(),
		UploadOptions{UpdateExistingPhotosToRawJpeg: true},
		1,
		NopReporter{},
	)
	if err != nil {
		t.Fatalf("uploadRawJpegPair: %v", err)
	}
	if skipped {
		t.Fatal("pair was skipped, want reconcile")
	}
	if mediaKey != "remote-jpeg" {
		t.Fatalf("media key = %q, want existing JPEG key", mediaKey)
	}
	if len(api.reconcileCommits) != 1 {
		t.Fatalf("reconcile commits = %+v, want one", api.reconcileCommits)
	}

	if len(api.singleCommits) != 0 {
		t.Fatalf("single commits = %+v, want none", api.singleCommits)
	}
	if got := api.reconcileCommits[0].JpegSHA1; !bytes.Equal(got, rawJpegTestSHA1(t, jpegPath)) {
		t.Fatalf("reconcile JPEG SHA-1 does not match")
	}
}
func TestUploadRawJpegPairNamesFailedComponent(t *testing.T) {
	directory := t.TempDir()
	jpegPath := writeRawJpegTestFile(t, directory, "IMG_0001.JPG", "jpeg-bytes")
	rawPath := writeRawJpegTestFile(t, directory, "IMG_0001.NEF", "raw-bytes")
	api := &fakeRawJpegAPI{pairCommitErr: &CreateMediaItemsError{Failures: []MediaItemFailure{{
		Index:                      1,
		InvalidArgumentErrorReason: 2,
	}}}}

	_, _, err := uploadRawJpegPair(
		context.Background(),
		api,
		RawJpegPair{RawPath: rawPath, JpegPath: jpegPath},
		testRawJpegPolicy(),
		UploadOptions{},
		1,
		NopReporter{},
	)
	if err == nil {
		t.Fatal("expected pair commit error")
	}
	for _, want := range []string{"RAW IMG_0001.NEF", "invalid argument reason 2", "JPEG 10 bytes", "RAW 9 bytes"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not contain %q", err, want)
		}
	}
}

func TestUploadRawJpegPairKeepsBothFilesWhenRawCommitFails(t *testing.T) {
	directory := t.TempDir()
	jpegPath := writeRawJpegTestFile(t, directory, "IMG_0001.JPG", "jpeg-bytes")
	rawPath := writeRawJpegTestFile(t, directory, "IMG_0001.NEF", "raw-bytes")
	api := &fakeRawJpegAPI{failPairCommit: true}

	mediaKey, skipped, err := uploadRawJpegPair(
		context.Background(),
		api,
		RawJpegPair{RawPath: rawPath, JpegPath: jpegPath},
		testRawJpegPolicy(),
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
	if len(api.pairCommits) != 1 {
		t.Fatalf("pair commits = %d, want one failed attempt", len(api.pairCommits))
	}
	for _, path := range []string{jpegPath, rawPath} {
		if _, statErr := os.Stat(path); statErr != nil {
			t.Fatalf("%s was deleted despite pair failure: %v", path, statErr)
		}
	}
}

func TestBuildRawJpegCreateMediaItemsRequestSetsSharedCaptureTime(t *testing.T) {
	token, err := newTestFinalizeToken()
	if err != nil {
		t.Fatal(err)
	}
	capturedAt := time.Date(2024, 7, 9, 18, 20, 27, 0, time.UTC)
	jpegHash := sha1.Sum([]byte("jpeg"))
	rawHash := sha1.Sum([]byte("raw"))
	serialized, err := BuildRawJpegCreateMediaItemsRequest(RawJpegCreateRequest{
		JpegToken:        token,
		RawToken:         token,
		JpegFileName:     "IMG_0001.JPG",
		RawFileName:      "IMG_0001.NEF",
		JpegSHA1:         jpegHash[:],
		RawSHA1:          rawHash[:],
		CapturedAt:       capturedAt,
		StoragePolicy:    3,
		UploadQuality:    1,
		UploadDeviceInfo: testRawJpegPolicy().UploadDeviceInfo,
	})
	if err != nil {
		t.Fatalf("BuildRawJpegCreateMediaItemsRequest: %v", err)
	}
	var request generated.CreateMediaItemsRequest
	if err := proto.Unmarshal(serialized, &request); err != nil {
		t.Fatalf("unmarshal request: %v", err)
	}
	if len(request.BlueprintArray) != 2 {
		t.Fatalf("blueprints = %d, want 2", len(request.BlueprintArray))
	}
	for index, blueprint := range request.BlueprintArray {
		if blueprint.EstimatedCaptureTime.GetSeconds() != capturedAt.Unix() {
			t.Fatalf("blueprint %d estimated capture time = %d, want %d", index, blueprint.EstimatedCaptureTime.GetSeconds(), capturedAt.Unix())
		}
		if blueprint.FilesystemCreateTime.GetSeconds() != capturedAt.Unix() || blueprint.FilesystemModTime.GetSeconds() != capturedAt.Unix() {
			t.Fatalf("blueprint %d filesystem times differ from capture time", index)
		}
	}
	if request.BlueprintArray[0].FileName != "IMG_0001.JPG" || request.BlueprintArray[1].FileName != "IMG_0001.NEF" {
		t.Fatalf("blueprint filenames = %q / %q", request.BlueprintArray[0].FileName, request.BlueprintArray[1].FileName)
	}
}

func TestBuildMediaItemCreateMediaItemsRequestSetsCaptureTime(t *testing.T) {
	token, err := newTestFinalizeToken()
	if err != nil {
		t.Fatal(err)
	}
	capturedAt := time.Date(2024, 7, 9, 18, 20, 27, 0, time.UTC)
	hash := sha1.Sum([]byte("photo"))
	serialized, err := BuildMediaItemCreateMediaItemsRequest(MediaItemCreateRequest{
		Token:            token,
		FileName:         "IMG_0001.JPG",
		SHA1:             hash[:],
		CapturedAt:       capturedAt,
		StoragePolicy:    3,
		UploadQuality:    1,
		UploadDeviceInfo: testRawJpegPolicy().UploadDeviceInfo,
	})
	if err != nil {
		t.Fatalf("BuildMediaItemCreateMediaItemsRequest: %v", err)
	}
	var request generated.CreateMediaItemsRequest
	if err := proto.Unmarshal(serialized, &request); err != nil {
		t.Fatalf("unmarshal request: %v", err)
	}
	if len(request.BlueprintArray) != 1 {
		t.Fatalf("blueprints = %d, want 1", len(request.BlueprintArray))
	}
	blueprint := request.BlueprintArray[0]
	if blueprint.EstimatedCaptureTime.GetSeconds() != capturedAt.Unix() {
		t.Fatalf("estimated capture time = %d, want %d", blueprint.EstimatedCaptureTime.GetSeconds(), capturedAt.Unix())
	}
	if blueprint.FileName != "IMG_0001.JPG" {
		t.Fatalf("filename = %q", blueprint.FileName)
	}
}
func TestBuildRawJpegReconcileMediaItemsRequestSetsOriginalRelationship(t *testing.T) {
	token, err := newTestFinalizeToken()
	if err != nil {
		t.Fatal(err)
	}
	capturedAt := time.Date(2024, 7, 9, 18, 20, 27, 0, time.UTC)
	rawHash := sha1.Sum([]byte("raw"))
	jpegHash := sha1.Sum([]byte("jpeg"))
	serialized, err := BuildRawJpegReconcileMediaItemsRequest(RawJpegReconcileRequest{
		RawToken:         token,
		RawFileName:      "IMG_0001.NEF",
		RawSHA1:          rawHash[:],
		JpegSHA1:         jpegHash[:],
		CapturedAt:       capturedAt,
		StoragePolicy:    3,
		UploadQuality:    1,
		UploadDeviceInfo: testRawJpegPolicy().UploadDeviceInfo,
	})
	if err != nil {
		t.Fatalf("BuildRawJpegReconcileMediaItemsRequest: %v", err)
	}
	var request generated.CreateMediaItemsRequest
	if err := proto.Unmarshal(serialized, &request); err != nil {
		t.Fatalf("unmarshal request: %v", err)
	}
	if len(request.BlueprintArray) != 1 {
		t.Fatalf("blueprints = %d, want 1", len(request.BlueprintArray))
	}
	blueprint := request.BlueprintArray[0]
	if blueprint.ReconcileInfo.GetReconcileType() != generated.ReconcileType_RECONCILE_TYPE_VIDEO_ORIGINAL {
		t.Fatalf("reconcile type = %v, want VIDEO_ORIGINAL", blueprint.ReconcileInfo.GetReconcileType())
	}
	if !bytes.Equal(blueprint.ReconcileInfo.GetSourceSha1(), jpegHash[:]) {
		t.Fatalf("reconcile source SHA-1 does not match the existing JPEG")
	}
	if blueprint.FileName != "IMG_0001.NEF" || !bytes.Equal(blueprint.SourceSha1, rawHash[:]) {
		t.Fatalf("blueprint does not describe the RAW component: %+v", blueprint)
	}
	if blueprint.EstimatedCaptureTime.GetSeconds() != capturedAt.Unix() {
		t.Fatalf("estimated capture time = %d, want %d", blueprint.EstimatedCaptureTime.GetSeconds(), capturedAt.Unix())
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
		testRawJpegPolicy(),
		UploadOptions{SetDateFromFilename: true},
		1,
		NopReporter{},
	); err != nil {
		t.Fatalf("uploadRawJpegPair: %v", err)
	}

	if len(api.pairCommits) != 1 {
		t.Fatalf("pair commits = %d, want 1 (%s)", len(api.pairCommits), fmt.Sprint(api.pairCommits))
	}
	if got := api.pairCommits[0].CapturedAt.Unix(); got != parsed.Unix() {
		t.Fatalf("capture time = %d, want %d", got, parsed.Unix())
	}
}
