package filetransfer

import (
	"context"
	"strings"
	"testing"

	filescontract "lite-nas/shared/contracts/files"
)

// sourceClient is a bounded in-memory File Service reply fixture.
type sourceClient struct {
	data            []byte
	identityChanges bool
	calls           int
	offsets         []int64
}

// Publish is outside this request/reply fixture.
func (*sourceClient) Publish(context.Context, string, any) error { return nil }

// Request replies with source identity or one protocol-sized chunk.
func (client *sourceClient) Request(_ context.Context, subject string, request, response any) error {
	client.calls++
	if subject != filescontract.SourceReadRPCSubject {
		return nil
	}
	read := request.(filescontract.SourceReadRequest)
	result := response.(*filescontract.SourceReadResponse)
	result.Size = int64(len(client.data))
	result.Identity = "source-v1"
	result.ContentType = "image/jpeg"
	if read.MetadataOnly {
		return nil
	}
	client.offsets = append(client.offsets, read.Offset)
	if client.identityChanges {
		result.Identity = "source-v2"
	}
	end := read.Offset + filescontract.SourceChunkBytes
	if end > result.Size {
		end = result.Size
	}
	result.Data = client.data[read.Offset:end]
	return nil
}

// Drain is unused by the source fixture.
func (*sourceClient) Drain() error { return nil }

// Close is unused by the source fixture.
func (*sourceClient) Close() {}

// TestChunkLengthBoundsSourceReplies checks the shared server-side chunk cap.
func TestChunkLengthBoundsSourceReplies(t *testing.T) {
	length, err := ChunkLength(filescontract.SourceChunkBytes+1, 0)
	if err != nil || length != filescontract.SourceChunkBytes {
		t.Fatalf("chunk length = %d, error = %v", length, err)
	}
}

// TestReadPrefixConsumesAuthorizedSource checks the metadata-first read flow.
func TestReadPrefixConsumesAuthorizedSource(t *testing.T) {
	client := &sourceClient{data: []byte("camera")}
	_, data, err := ReadPrefix(t.Context(), client, "/photos/camera.jpg", strings.Repeat("g", 43), 16<<20)
	if err != nil || string(data) != "camera" {
		t.Fatalf("source data = %q, error = %v", data, err)
	}
}

// TestReadPrefixRejectsChangedSource prevents mixed-version source bytes.
func TestReadPrefixRejectsChangedSource(t *testing.T) {
	client := &sourceClient{data: []byte("camera"), identityChanges: true}
	_, _, err := ReadPrefix(t.Context(), client, "/photos/camera.jpg", strings.Repeat("g", 43), 16<<20)
	if err == nil {
		t.Fatal("changed source was accepted")
	}
}

// TestReadPrefixDoesNotFetchDataForZeroLimit keeps non-image metadata cheap.
func TestReadPrefixDoesNotFetchDataForZeroLimit(t *testing.T) {
	client := &sourceClient{data: []byte("video")}
	_, _, err := ReadPrefix(t.Context(), client, "/photos/movie.mp4", strings.Repeat("g", 43), 0)
	if err != nil || client.calls != 1 {
		t.Fatalf("source calls = %d, error = %v", client.calls, err)
	}
}

// TestReadPrefixAdvancesByProtocolChunks checks a multi-reply file read.
func TestReadPrefixAdvancesByProtocolChunks(t *testing.T) {
	client := &sourceClient{data: make([]byte, filescontract.SourceChunkBytes+1)}
	_, _, err := ReadPrefix(t.Context(), client, "/photos/camera.jpg", strings.Repeat("g", 43), 16<<20)
	if err != nil || len(client.offsets) != 2 || client.offsets[1] != filescontract.SourceChunkBytes {
		t.Fatalf("chunk offsets = %v, error = %v", client.offsets, err)
	}
}
