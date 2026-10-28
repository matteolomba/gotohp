package core

import (
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"app/generated"

	"google.golang.org/protobuf/proto"
)

// MediaItemCreateRequest describes one normal photo commit through the modern
// CreateMediaItems request. It carries estimatedCaptureTime so the server sees
// the same capture moment that Google Photos uses when grouping RAW and JPEG.
type MediaItemCreateRequest struct {
	Token            ScottyFinalizeToken
	FileName         string
	SHA1             []byte
	CapturedAt       time.Time
	StoragePolicy    int64
	UploadQuality    int64
	UploadDeviceInfo UploadDeviceInfo
}

// RawJpegCreateRequest commits a RAW and JPEG as two blueprints in one request.
// Both blueprints share estimatedCaptureTime and filesystem timestamps.
type RawJpegCreateRequest struct {
	JpegToken        ScottyFinalizeToken
	RawToken         ScottyFinalizeToken
	JpegFileName     string
	RawFileName      string
	JpegSHA1         []byte
	RawSHA1          []byte
	CapturedAt       time.Time
	StoragePolicy    int64
	UploadQuality    int64
	UploadDeviceInfo UploadDeviceInfo
}

func BuildMediaItemCreateMediaItemsRequest(input MediaItemCreateRequest) ([]byte, error) {
	if err := validateMediaItemCreateRequest(input.Token, input.FileName, input.SHA1, input.CapturedAt, input.StoragePolicy, input.UploadQuality, input.UploadDeviceInfo); err != nil {
		return nil, err
	}
	return buildCreateMediaItemsRequest(
		[]*generated.MediaItemBlueprint{
			buildMediaItemBlueprint(input.Token, input.FileName, input.SHA1, input.CapturedAt, input.StoragePolicy, input.UploadQuality),
		},
		input.UploadDeviceInfo,
	)
}

// RawJpegReconcileRequest attaches a RAW blueprint to an existing JPEG by SHA-1.
// It mirrors the Live Photo repair path, using the original-media reconcile type.
type RawJpegReconcileRequest struct {
	RawToken         ScottyFinalizeToken
	RawFileName      string
	RawSHA1          []byte
	JpegSHA1         []byte
	CapturedAt       time.Time
	StoragePolicy    int64
	UploadQuality    int64
	UploadDeviceInfo UploadDeviceInfo
}

func BuildRawJpegReconcileMediaItemsRequest(input RawJpegReconcileRequest) ([]byte, error) {
	if err := validateMediaItemCreateRequest(input.RawToken, input.RawFileName, input.RawSHA1, input.CapturedAt, input.StoragePolicy, input.UploadQuality, input.UploadDeviceInfo); err != nil {
		return nil, fmt.Errorf("RAW component: %w", err)
	}
	if len(input.JpegSHA1) != sha1.Size {
		return nil, fmt.Errorf("existing JPEG SHA-1 must contain %d bytes", sha1.Size)
	}
	blueprint := buildMediaItemBlueprint(input.RawToken, input.RawFileName, input.RawSHA1, input.CapturedAt, input.StoragePolicy, input.UploadQuality)
	blueprint.ReconcileInfo = &generated.ReconcileInfo{
		ReconcileType: generated.ReconcileType_RECONCILE_TYPE_VIDEO_ORIGINAL,
		SourceSha1:    input.JpegSHA1,
	}
	return buildCreateMediaItemsRequest([]*generated.MediaItemBlueprint{blueprint}, input.UploadDeviceInfo)
}

func BuildRawJpegCreateMediaItemsRequest(input RawJpegCreateRequest) ([]byte, error) {
	if err := validateMediaItemCreateRequest(input.JpegToken, input.JpegFileName, input.JpegSHA1, input.CapturedAt, input.StoragePolicy, input.UploadQuality, input.UploadDeviceInfo); err != nil {
		return nil, fmt.Errorf("JPEG component: %w", err)
	}
	if err := validateMediaItemCreateRequest(input.RawToken, input.RawFileName, input.RawSHA1, input.CapturedAt, input.StoragePolicy, input.UploadQuality, input.UploadDeviceInfo); err != nil {
		return nil, fmt.Errorf("RAW component: %w", err)
	}
	return buildCreateMediaItemsRequest(
		[]*generated.MediaItemBlueprint{
			buildMediaItemBlueprint(input.JpegToken, input.JpegFileName, input.JpegSHA1, input.CapturedAt, input.StoragePolicy, input.UploadQuality),
			buildMediaItemBlueprint(input.RawToken, input.RawFileName, input.RawSHA1, input.CapturedAt, input.StoragePolicy, input.UploadQuality),
		},
		input.UploadDeviceInfo,
	)
}

func buildCreateMediaItemsRequest(blueprints []*generated.MediaItemBlueprint, device UploadDeviceInfo) ([]byte, error) {
	resultItemMask, err := base64.StdEncoding.DecodeString(livePhotoResultItemMaskBase64)
	if err != nil {
		return nil, fmt.Errorf("decode result item mask: %w", err)
	}
	request := generated.CreateMediaItemsRequest{
		BlueprintArray:   blueprints,
		UploadDeviceInfo: uploadDeviceInfoProto(device),
		ResultItemMask:   resultItemMask,
	}
	return marshalCreateMediaItemsRequest(&request)
}

func validateMediaItemCreateRequest(token ScottyFinalizeToken, fileName string, hash []byte, capturedAt time.Time, storagePolicy, uploadQuality int64, device UploadDeviceInfo) error {
	if _, err := ParseScottyFinalizeToken(token.Raw); err != nil {
		return fmt.Errorf("invalid finalize token: %w", err)
	}
	if strings.TrimSpace(fileName) == "" {
		return fmt.Errorf("filename is required")
	}
	if len(hash) != sha1.Size {
		return fmt.Errorf("SHA-1 must contain %d bytes", sha1.Size)
	}
	if capturedAt.IsZero() {
		return fmt.Errorf("capture time is required")
	}
	if storagePolicy <= 0 || uploadQuality <= 0 {
		return fmt.Errorf("storage policy and upload quality must be positive")
	}
	if device.Model == "" || device.Make == "" || device.AndroidAPIVersion <= 0 {
		return fmt.Errorf("complete Android upload device information is required")
	}
	return nil
}

func buildMediaItemBlueprint(token ScottyFinalizeToken, fileName string, hash []byte, capturedAt time.Time, storagePolicy, uploadQuality int64) *generated.MediaItemBlueprint {
	return &generated.MediaItemBlueprint{
		UploadToken:          token.Raw,
		FileName:             fileName,
		SourceSha1:           hash,
		EstimatedCaptureTime: createMediaItemsTimestamp(capturedAt),
		FilesystemCreateTime: createMediaItemsTimestamp(capturedAt),
		FilesystemModTime:    createMediaItemsTimestamp(capturedAt),
		StoragePolicy:        storagePolicy,
		UploadQuality:        uploadQuality,
	}
}

func uploadDeviceInfoProto(device UploadDeviceInfo) *generated.UploadDeviceInfo {
	return &generated.UploadDeviceInfo{
		Model:             device.Model,
		Make:              device.Make,
		AndroidApiVersion: device.AndroidAPIVersion,
	}
}

func marshalCreateMediaItemsRequest(request *generated.CreateMediaItemsRequest) ([]byte, error) {
	serialized, err := proto.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("marshal create-media request: %w", err)
	}
	return serialized, nil
}
