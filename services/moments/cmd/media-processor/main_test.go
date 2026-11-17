package main

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"strings"
	"testing"

	filescontract "lite-nas/shared/contracts/files"
	momentscontract "lite-nas/shared/contracts/moments"
)

// sourceClient replies with one authorized source to the processor's read requests.
type sourceClient struct {
	data  []byte
	calls int
}

// Publish is outside this request/reply fixture.
func (*sourceClient) Publish(context.Context, string, any) error { return nil }

// Request returns identity first and bounded content only when requested.
func (client *sourceClient) Request(_ context.Context, _ string, request, response any) error {
	client.calls++
	read := request.(filescontract.SourceReadRequest)
	result := response.(*filescontract.SourceReadResponse)
	result.Size = int64(len(client.data))
	result.Identity = "source-v1"
	result.ContentType = "image/png"
	if !read.MetadataOnly {
		result.Data = client.data[read.Offset:]
	}
	return nil
}

// Drain is unused by the test client.
func (*sourceClient) Drain() error { return nil }

// Close is unused by the test client.
func (*sourceClient) Close() {}

// TestProcessorExtractsAuthorizedDimensions covers moments-backend/FR-004.
func TestProcessorExtractsAuthorizedDimensions(t *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 2, 3))); err != nil {
		t.Fatal(err)
	}
	client := &sourceClient{data: encoded.Bytes()}
	metadata, err := processMedia(t.Context(), client, momentscontract.MediaProcessRequest{Path: "/photos/image.png", Grant: strings.Repeat("g", 43)})
	if err != nil {
		t.Fatal(err)
	}
	if metadata.Width == nil || *metadata.Width != 2 {
		t.Fatalf("image width = %v", metadata.Width)
	}
}

// TestProcessorDoesNotFetchVideoBytes keeps large source inspection bounded.
func TestProcessorDoesNotFetchVideoBytes(t *testing.T) {
	client := &sourceClient{data: []byte("video")}
	_, err := processMedia(t.Context(), client, momentscontract.MediaProcessRequest{Path: "/photos/movie.mp4", Grant: strings.Repeat("g", 43)})
	if err != nil {
		t.Fatal(err)
	}
	if client.calls != 1 {
		t.Fatalf("file reads = %d, want one authorization lookup", client.calls)
	}
}
