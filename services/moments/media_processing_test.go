package main

import (
	"context"
	"strings"
	"testing"

	momentscontract "lite-nas/shared/contracts/moments"
	"lite-nas/shared/messaging"
)

// mediaProcessorClient records the source passed to the dedicated processor.
type mediaProcessorClient struct {
	request momentscontract.MediaProcessRequest
}

// Publish is unused by the processor request fixture.
func (*mediaProcessorClient) Publish(context.Context, string, any) error { return nil }

// Request returns the established metadata shape for one granted source.
func (client *mediaProcessorClient) Request(_ context.Context, subject string, request, response any) error {
	if subject != momentscontract.MediaProcessRPCSubject {
		return messaging.ErrHandlerFailed
	}
	client.request = request.(momentscontract.MediaProcessRequest)
	*response.(*sourceMetadata) = sourceMetadata{
		Path: client.request.Path, MediaType: "IMAGE", ContentType: "image/jpeg",
	}
	return nil
}

// Drain is unused by the processor request fixture.
func (*mediaProcessorClient) Drain() error { return nil }

// Close is unused by the processor request fixture.
func (*mediaProcessorClient) Close() {}

// TestMediaProcessorGetsGrantAndPath covers moments-backend/FR-004.
func TestMediaProcessorGetsGrantAndPath(t *testing.T) {
	client := &mediaProcessorClient{}
	manager := &scanManager{places: &cityIndex{messaging: client}}
	grant := strings.Repeat("g", 43)
	_, err := manager.processedSourceMetadata(t.Context(), grant, "/photos/camera.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if client.request != (momentscontract.MediaProcessRequest{Path: "/photos/camera.jpg", Grant: grant}) {
		t.Fatalf("processor source = %+v", client.request)
	}
}

// TestMediaProcessorRejectsInvalidSource keeps malformed grants away from NATS.
func TestMediaProcessorRejectsInvalidSource(t *testing.T) {
	manager := &scanManager{places: &cityIndex{messaging: &mediaProcessorClient{}}}
	_, err := manager.processedSourceMetadata(t.Context(), "short", "/photos/camera.jpg")
	if err == nil {
		t.Fatal("invalid source was accepted")
	}
}
