package core

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type rawJpegUploadAPI interface {
	FindRemoteMediaByHash(hash []byte) (string, error)
	GetUploadToken(sha1Hash string, fileSize int64) (string, error)
	UploadFileWithProgress(ctx context.Context, filePath string, uploadToken string, onProgress UploadProgressCallback) (ScottyFinalizeToken, error)
	CommitMediaItem(input MediaItemCreateRequest) (string, error)
	CommitRawJpeg(input RawJpegCreateRequest) (string, error)
}

// uploadRawJpegPair uploads both versions of one shot. The JPEG is the display
// primary; both commits use the same timestamp so Google Photos receives the
// same capture metadata for the pair instead of two unrelated file times.
func uploadRawJpegPair(
	ctx context.Context,
	api rawJpegUploadAPI,
	pair RawJpegPair,
	policy LivePhotoCommitPolicy,
	opts UploadOptions,
	workerID int,
	reporter UploadReporter,
) (mediaKey string, skipped bool, err error) {
	jpegInfo, err := os.Stat(pair.JpegPath)
	if err != nil {
		return "", false, fmt.Errorf("stat RAW+JPEG JPEG: %w", err)
	}
	rawInfo, err := os.Stat(pair.RawPath)
	if err != nil {
		return "", false, fmt.Errorf("stat RAW+JPEG RAW: %w", err)
	}
	totalBytes := jpegInfo.Size() + rawInfo.Size()
	displayName := filepath.Base(pair.JpegPath) + " + " + filepath.Base(pair.RawPath)

	reporter.ThreadStatus(ThreadStatus{
		WorkerID: workerID,
		Status:   "hashing",
		FilePath: pair.JpegPath,
		FileName: displayName,
		Message:  "Hashing RAW + JPEG pair...",
	})
	jpegSHA1, err := CalculateSHA1(ctx, pair.JpegPath)
	if err != nil {
		return "", false, fmt.Errorf("hash RAW+JPEG JPEG: %w", err)
	}
	rawSHA1, err := CalculateSHA1(ctx, pair.RawPath)
	if err != nil {
		return "", false, fmt.Errorf("hash RAW+JPEG RAW: %w", err)
	}

	reporter.ThreadStatus(ThreadStatus{
		WorkerID: workerID,
		Status:   "checking",
		FilePath: pair.JpegPath,
		FileName: displayName,
		Message:  "Checking both RAW + JPEG components...",
	})
	var jpegRemoteKey, rawRemoteKey string
	if !opts.ForceUpload {
		jpegRemoteKey, err = api.FindRemoteMediaByHash(jpegSHA1)
		if err != nil {
			reporter.ThreadStatus(ThreadStatus{
				WorkerID: workerID,
				Status:   "checking",
				FilePath: pair.JpegPath,
				FileName: displayName,
				Message:  fmt.Sprintf("JPEG hash check warning: %v, proceeding with upload", err),
			})
			jpegRemoteKey = ""
		}
		rawRemoteKey, err = api.FindRemoteMediaByHash(rawSHA1)
		if err != nil {
			reporter.ThreadStatus(ThreadStatus{
				WorkerID: workerID,
				Status:   "checking",
				FilePath: pair.JpegPath,
				FileName: displayName,
				Message:  fmt.Sprintf("RAW hash check warning: %v, proceeding with upload", err),
			})
			rawRemoteKey = ""
		}
		if jpegRemoteKey != "" && rawRemoteKey != "" {
			reporter.TotalBytesDelta(-totalBytes)
			reporter.ThreadStatus(ThreadStatus{
				WorkerID: workerID,
				Status:   "skipped",
				FilePath: pair.JpegPath,
				FileName: displayName,
				Message:  "Skipped: both RAW and JPEG already exist remotely",
			})
			return "", true, nil
		}
	}

	remainingBytes := totalBytes
	if jpegRemoteKey != "" {
		remainingBytes -= jpegInfo.Size()
		reporter.TotalBytesDelta(-jpegInfo.Size())
	}
	if rawRemoteKey != "" {
		remainingBytes -= rawInfo.Size()
		reporter.TotalBytesDelta(-rawInfo.Size())
	}
	uploadTime := rawJpegUploadTime(pair.JpegPath, jpegInfo, opts.SetDateFromFilename)
	var uploadedBytes int64
	var jpegToken, rawToken ScottyFinalizeToken

	if jpegRemoteKey == "" {
		jpegToken, err = uploadRawJpegComponent(ctx, api, pair.JpegPath, pair.JpegPath, jpegInfo.Size(), jpegSHA1, uploadedBytes, remainingBytes, workerID, displayName, reporter)
		if err != nil {
			return "", false, fmt.Errorf("upload RAW+JPEG JPEG component: %w", err)
		}
		uploadedBytes += jpegInfo.Size()
	}
	if rawRemoteKey == "" {
		rawToken, err = uploadRawJpegComponent(ctx, api, pair.RawPath, pair.JpegPath, rawInfo.Size(), rawSHA1, uploadedBytes, remainingBytes, workerID, displayName, reporter)
		if err != nil {
			return "", false, fmt.Errorf("upload RAW+JPEG RAW component: %w", err)
		}
		uploadedBytes += rawInfo.Size()
	}

	reporter.ThreadStatus(ThreadStatus{
		WorkerID:      workerID,
		Status:        "finalizing",
		FilePath:      pair.JpegPath,
		FileName:      displayName,
		Message:       "Committing RAW + JPEG...",
		BytesUploaded: uploadedBytes,
		BytesTotal:    remainingBytes,
	})

	switch {
	case jpegRemoteKey == "" && rawRemoteKey == "":
		mediaKey, err = api.CommitRawJpeg(RawJpegCreateRequest{
			JpegToken:        jpegToken,
			RawToken:         rawToken,
			JpegFileName:     jpegInfo.Name(),
			RawFileName:      rawInfo.Name(),
			JpegSHA1:         jpegSHA1,
			RawSHA1:          rawSHA1,
			CapturedAt:       uploadTime,
			StoragePolicy:    policy.StoragePolicy,
			UploadQuality:    policy.UploadQuality,
			UploadDeviceInfo: policy.UploadDeviceInfo,
		})
		if err != nil {
			return "", false, fmt.Errorf("commit RAW+JPEG pair: %w", err)
		}
	case jpegRemoteKey == "":
		mediaKey, err = api.CommitMediaItem(MediaItemCreateRequest{
			Token:            jpegToken,
			FileName:         jpegInfo.Name(),
			SHA1:             jpegSHA1,
			CapturedAt:       uploadTime,
			StoragePolicy:    policy.StoragePolicy,
			UploadQuality:    policy.UploadQuality,
			UploadDeviceInfo: policy.UploadDeviceInfo,
		})
		if err != nil {
			return "", false, fmt.Errorf("commit RAW+JPEG JPEG: %w", err)
		}
	case rawRemoteKey == "":
		if _, err := api.CommitMediaItem(MediaItemCreateRequest{
			Token:            rawToken,
			FileName:         rawInfo.Name(),
			SHA1:             rawSHA1,
			CapturedAt:       uploadTime,
			StoragePolicy:    policy.StoragePolicy,
			UploadQuality:    policy.UploadQuality,
			UploadDeviceInfo: policy.UploadDeviceInfo,
		}); err != nil {
			return "", false, fmt.Errorf("commit RAW+JPEG RAW: %w", err)
		}
		mediaKey = jpegRemoteKey
	}

	if mediaKey == "" {
		return "", false, fmt.Errorf("RAW+JPEG media key not received")
	}
	if opts.DeleteFromHost {
		if err := removeRawJpegFiles(pair); err != nil {
			return mediaKey, false, err
		}
	}
	return mediaKey, false, nil
}

func uploadRawJpegComponent(
	ctx context.Context,
	api rawJpegUploadAPI,
	componentPath string,
	progressPath string,
	size int64,
	hash []byte,
	completedBytes int64,
	totalBytes int64,
	workerID int,
	displayName string,
	reporter UploadReporter,
) (ScottyFinalizeToken, error) {
	uploadSession, err := api.GetUploadToken(base64.StdEncoding.EncodeToString(hash), size)
	if err != nil {
		return ScottyFinalizeToken{}, err
	}
	progress := func(bytesUploaded, _ int64, attempt int) {
		message := "Uploading RAW + JPEG pair..."
		if attempt > 1 {
			message = fmt.Sprintf("Retrying RAW + JPEG component (attempt %d)...", attempt)
		}
		reporter.ThreadStatus(ThreadStatus{
			WorkerID:      workerID,
			Status:        "uploading",
			FilePath:      progressPath,
			FileName:      displayName,
			Message:       message,
			BytesUploaded: completedBytes + bytesUploaded,
			BytesTotal:    totalBytes,
			Attempt:       attempt,
		})
	}
	return api.UploadFileWithProgress(ctx, componentPath, uploadSession, progress)
}

func rawJpegUploadTime(path string, info os.FileInfo, setDateFromFilename bool) time.Time {
	uploadTime := info.ModTime()
	if setDateFromFilename {
		if parsed, ok := parseTimestampFromFilename(path); ok {
			uploadTime = parsed
		}
	}
	return uploadTime
}

func removeRawJpegFiles(pair RawJpegPair) error {
	for _, path := range []string{pair.RawPath, pair.JpegPath} {
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("RAW+JPEG uploaded but failed to delete %s: %w", filepath.Base(path), err)
		}
	}
	return nil
}
