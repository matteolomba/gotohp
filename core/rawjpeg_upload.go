package core

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type rawJpegUploadAPI interface {
	FindRemoteMediaByHash(hash []byte) (string, error)
	GetUploadToken(sha1Hash string, fileSize int64) (string, error)
	UploadFileWithProgress(ctx context.Context, filePath string, uploadToken string, onProgress UploadProgressCallback) (ScottyFinalizeToken, error)
	CommitMediaItem(input MediaItemCreateRequest) (string, error)
	CommitRawJpeg(input RawJpegCreateRequest) (string, error)
	CommitRawJpegReconcile(input RawJpegReconcileRequest) (string, error)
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
	const documentedPhotoLimit = int64(200 * 1024 * 1024)
	if jpegInfo.Size() > documentedPhotoLimit || rawInfo.Size() > documentedPhotoLimit {
		reporter.Warning(PreflightWarning{
			Paths: []string{pair.JpegPath, pair.RawPath},
			Code:  "file-size-over-limit",
			Message: fmt.Sprintf(
				"File size may exceed Google Photos' 200 MB photo limit: JPEG %d MB, RAW %d MB",
				jpegInfo.Size()/(1024*1024),
				rawInfo.Size()/(1024*1024),
			),
		})
	}
	totalBytes := jpegInfo.Size() + rawInfo.Size()
	displayName := filepath.Base(pair.JpegPath) + " + " + filepath.Base(pair.RawPath)
	components := []UploadComponentStatus{
		{FilePath: pair.JpegPath, FileName: filepath.Base(pair.JpegPath), Status: "hashing", BytesTotal: jpegInfo.Size()},
		{FilePath: pair.RawPath, FileName: filepath.Base(pair.RawPath), Status: "hashing", BytesTotal: rawInfo.Size()},
	}
	componentSnapshot := func() []UploadComponentStatus {
		return append([]UploadComponentStatus(nil), components...)
	}
	report := func(status, message string, uploadedBytes, total int64) {
		reporter.ThreadStatus(ThreadStatus{
			WorkerID:      workerID,
			Status:        status,
			FilePath:      pair.JpegPath,
			FileName:      displayName,
			Message:       message,
			BytesUploaded: uploadedBytes,
			BytesTotal:    total,
			Components:    componentSnapshot(),
		})
	}

	report("hashing", "Hashing RAW + JPEG pair...", 0, totalBytes)
	jpegSHA1, err := CalculateSHA1(ctx, pair.JpegPath)
	if err != nil {
		return "", false, fmt.Errorf("hash RAW+JPEG JPEG: %w", err)
	}
	rawSHA1, err := CalculateSHA1(ctx, pair.RawPath)
	if err != nil {
		return "", false, fmt.Errorf("hash RAW+JPEG RAW: %w", err)
	}

	components[0].Status = "checking"
	components[1].Status = "checking"
	report("checking", "Checking both RAW + JPEG components...", 0, totalBytes)
	var jpegRemoteKey, rawRemoteKey string
	if !opts.ForceUpload {
		jpegRemoteKey, err = api.FindRemoteMediaByHash(jpegSHA1)
		if err != nil {
			report("checking", fmt.Sprintf("JPEG hash check warning: %v, proceeding with upload", err), 0, totalBytes)
			jpegRemoteKey = ""
		}
		rawRemoteKey, err = api.FindRemoteMediaByHash(rawSHA1)
		if err != nil {
			report("checking", fmt.Sprintf("RAW hash check warning: %v, proceeding with upload", err), 0, totalBytes)
			rawRemoteKey = ""
		}
		if jpegRemoteKey != "" && rawRemoteKey != "" {
			components[0].Status = "skipped"
			components[0].BytesUploaded = jpegInfo.Size()
			components[1].Status = "skipped"
			components[1].BytesUploaded = rawInfo.Size()
			reporter.TotalBytesDelta(-totalBytes)
			report("skipped", "Skipped: both RAW and JPEG already exist remotely. Enable Force Upload and re-upload to send them together.", 0, 0)
			return "", true, nil
		}
	}
	if jpegRemoteKey != "" {
		components[0].Status = "skipped"
		components[0].BytesUploaded = jpegInfo.Size()
	} else {
		components[0].Status = "pending"
	}
	if rawRemoteKey != "" {
		components[1].Status = "skipped"
		components[1].BytesUploaded = rawInfo.Size()
	} else {
		components[1].Status = "pending"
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
		jpegToken, err = uploadRawJpegComponent(ctx, api, pair.JpegPath, jpegInfo.Size(), jpegSHA1, func(bytesUploaded int64, attempt int) {
			components[0].Status = "uploading"
			components[0].BytesUploaded = bytesUploaded
			message := "Uploading RAW + JPEG pair..."
			if attempt > 1 {
				message = fmt.Sprintf("Retrying JPEG component (attempt %d)...", attempt)
			}
			report("uploading", message, uploadedBytes+bytesUploaded, remainingBytes)
		})
		if err != nil {
			return "", false, fmt.Errorf("upload RAW+JPEG JPEG component: %w", err)
		}
		components[0].Status = "completed"
		components[0].BytesUploaded = jpegInfo.Size()
		uploadedBytes += jpegInfo.Size()
	}
	if rawRemoteKey == "" {
		rawToken, err = uploadRawJpegComponent(ctx, api, pair.RawPath, rawInfo.Size(), rawSHA1, func(bytesUploaded int64, attempt int) {
			components[1].Status = "uploading"
			components[1].BytesUploaded = bytesUploaded
			message := "Uploading RAW + JPEG pair..."
			if attempt > 1 {
				message = fmt.Sprintf("Retrying RAW component (attempt %d)...", attempt)
			}
			report("uploading", message, uploadedBytes+bytesUploaded, remainingBytes)
		})
		if err != nil {
			return "", false, fmt.Errorf("upload RAW+JPEG RAW component: %w", err)
		}
		components[1].Status = "completed"
		components[1].BytesUploaded = rawInfo.Size()
		uploadedBytes += rawInfo.Size()
	}

	report("finalizing", "Committing RAW + JPEG...", uploadedBytes, remainingBytes)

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
			return "", false, rawJpegPairCommitError(err, jpegInfo, rawInfo)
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
			return "", false, fmt.Errorf("commit JPEG %s (%d bytes): %w", jpegInfo.Name(), jpegInfo.Size(), err)
		}
	case rawRemoteKey == "":
		if opts.UpdateExistingPhotosToRawJpeg {
			if _, err := api.CommitRawJpegReconcile(RawJpegReconcileRequest{
				RawToken:         rawToken,
				RawFileName:      rawInfo.Name(),
				RawSHA1:          rawSHA1,
				JpegSHA1:         jpegSHA1,
				CapturedAt:       uploadTime,
				StoragePolicy:    policy.StoragePolicy,
				UploadQuality:    policy.UploadQuality,
				UploadDeviceInfo: policy.UploadDeviceInfo,
			}); err != nil {
				return "", false, fmt.Errorf("attach RAW %s (%d bytes) to existing JPEG %s (%d bytes): %w", rawInfo.Name(), rawInfo.Size(), jpegInfo.Name(), jpegInfo.Size(), err)
			}
		} else if _, err := api.CommitMediaItem(MediaItemCreateRequest{
			Token:            rawToken,
			FileName:         rawInfo.Name(),
			SHA1:             rawSHA1,
			CapturedAt:       uploadTime,
			StoragePolicy:    policy.StoragePolicy,
			UploadQuality:    policy.UploadQuality,
			UploadDeviceInfo: policy.UploadDeviceInfo,
		}); err != nil {
			return "", false, fmt.Errorf("commit RAW %s (%d bytes): %w", rawInfo.Name(), rawInfo.Size(), err)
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
	size int64,
	hash []byte,
	onProgress func(bytesUploaded int64, attempt int),
) (ScottyFinalizeToken, error) {
	uploadSession, err := api.GetUploadToken(base64.StdEncoding.EncodeToString(hash), size)
	if err != nil {
		return ScottyFinalizeToken{}, err
	}
	progress := func(bytesUploaded, _ int64, attempt int) {
		onProgress(bytesUploaded, attempt)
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

func rawJpegPairCommitError(err error, jpegInfo, rawInfo os.FileInfo) error {
	var apiErr *CreateMediaItemsError
	if errors.As(err, &apiErr) {
		details := make([]string, 0, len(apiErr.Failures))
		for _, failure := range apiErr.Failures {
			name := fmt.Sprintf("response item %d", failure.Index)
			switch failure.Index {
			case 0:
				name = "JPEG " + jpegInfo.Name()
			case 1:
				name = "RAW " + rawInfo.Name()
			}
			details = append(details, fmt.Sprintf("%s: %s", name, failure.Reason()))
		}
		return fmt.Errorf("commit RAW+JPEG pair (JPEG %d bytes, RAW %d bytes): %s", jpegInfo.Size(), rawInfo.Size(), strings.Join(details, "; "))
	}
	return fmt.Errorf("commit RAW+JPEG pair (JPEG %s, %d bytes; RAW %s, %d bytes): %w", jpegInfo.Name(), jpegInfo.Size(), rawInfo.Name(), rawInfo.Size(), err)
}
