package core

import (
	"errors"
	"strings"
	"testing"

	"app/generated"

	"google.golang.org/protobuf/proto"
)

func TestParseCreateMediaItemsResponseReportsFailedItems(t *testing.T) {
	response := &generated.CreateMediaItemsResponse{
		Item: []*generated.CreateMediaItemResponseItem{
			{ResultItem: &generated.CreateMediaItemResult{MediaKey: "jpeg-key"}},
			{
				UploadToken:                []byte("raw-token"),
				Code:                       3,
				InvalidArgumentErrorReason: 2,
			},
		},
	}
	serialized, err := proto.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}

	mediaKey, err := parseCreateMediaItemsResponse(serialized)
	if mediaKey != "jpeg-key" {
		t.Fatalf("media key = %q, want jpeg-key", mediaKey)
	}
	var apiErr *CreateMediaItemsError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v, want CreateMediaItemsError", err)
	}
	if len(apiErr.Failures) != 1 {
		t.Fatalf("failures = %+v, want one", apiErr.Failures)
	}
	failure := apiErr.Failures[0]
	if failure.Index != 1 || failure.Code != 3 || failure.InvalidArgumentErrorReason != 2 {
		t.Fatalf("failure = %+v, want index 1 code 3 reason 2", failure)
	}
	if !strings.Contains(err.Error(), "invalid argument reason 2") {
		t.Fatalf("error message = %q, want reason detail", err)
	}
}

func TestParseCreateMediaItemsResponseAllSuccess(t *testing.T) {
	response := &generated.CreateMediaItemsResponse{
		Item: []*generated.CreateMediaItemResponseItem{
			{ResultItem: &generated.CreateMediaItemResult{MediaKey: "first-key"}},
			{ResultItem: &generated.CreateMediaItemResult{MediaKey: "second-key"}},
		},
	}
	serialized, err := proto.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	mediaKey, err := parseCreateMediaItemsResponse(serialized)
	if err != nil {
		t.Fatalf("parseCreateMediaItemsResponse: %v", err)
	}
	if mediaKey != "first-key" {
		t.Fatalf("media key = %q, want first-key", mediaKey)
	}
}

func TestParseCreateMediaItemsResponseEmpty(t *testing.T) {
	serialized, err := proto.Marshal(&generated.CreateMediaItemsResponse{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseCreateMediaItemsResponse(serialized); err == nil {
		t.Fatal("expected an empty-response error")
	}
}
