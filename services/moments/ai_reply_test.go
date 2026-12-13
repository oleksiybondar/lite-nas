package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"testing"

	"lite-nas/shared/testutil/messagingtest"
)

func TestCaptionReplyRejectsUnexpectedFields(t *testing.T) {
	var reply captionResult
	err := json.Unmarshal([]byte(`{"caption":"A picture","extra":"unrecognized"}`), &reply)
	if !errors.Is(err, errInvalidAIReply) {
		t.Fatalf("unexpected field returned %v", err)
	}
}

func TestCaptionReplyRejectsDuplicateFields(t *testing.T) {
	var reply captionResult
	err := json.Unmarshal([]byte(`{"caption":"first","caption":"second"}`), &reply)
	if !errors.Is(err, errInvalidAIReply) {
		t.Fatalf("ambiguous caption returned %v", err)
	}
}

func TestTranslationReplyRejectsUnrecognizedModel(t *testing.T) {
	var reply localTranslationReply
	err := json.Unmarshal([]byte(`{"value":"text","model":"unrecognized"}`), &reply)
	if !errors.Is(err, errInvalidAIReply) {
		t.Fatalf("unrecognized model returned %v", err)
	}
}

func TestEmbeddingReplyRejectsNonfiniteValues(t *testing.T) {
	reply := embeddingReply{Vectors: []string{
		base64.StdEncoding.EncodeToString(encodeVector([]float32{float32(math.Inf(1))})),
	}}
	if _, err := reply.vectors(1, 1); !errors.Is(err, errInvalidAIReply) {
		t.Fatalf("nonfinite coordinate returned %v", err)
	}
}

func TestCaptionWriteRejectsControlCharacters(t *testing.T) {
	manager, _ := mustCaptionScanFixture(t)
	err := writeValidatedCaption(t.Context(), manager.store.db, "/home/alice/a.jpg", "caption\x00", captionModel)
	if !errors.Is(err, errInvalidAIReply) {
		t.Fatalf("invalid caption write returned %v", err)
	}
}

func TestCaptionWritePreservesLiteralText(t *testing.T) {
	manager, _ := mustCaptionScanFixture(t)
	const path = "/home/alice/a.jpg"
	const caption = "Olena's <photo> & the $5 ticket"
	if err := writeValidatedCaption(t.Context(), manager.store.db, path, caption, captionModel); err != nil {
		t.Fatal(err)
	}
	var saved string
	if err := manager.store.db.QueryRowContext(t.Context(), `SELECT caption FROM media_captions WHERE path=?`, path).Scan(&saved); err != nil {
		t.Fatal(err)
	}
	if saved != caption {
		t.Fatalf("caption stored as %q", saved)
	}
}

func TestEmbeddingWriteRejectsUnnormalizedVector(t *testing.T) {
	manager, _ := mustCaptionScanFixture(t)
	err := manager.store.saveScanEmbedding(t.Context(), false, "/home/alice/a.jpg", e5Model, "hash", 1, []float32{2})
	if !errors.Is(err, errInvalidAIReply) {
		t.Fatalf("unnormalized embedding write returned %v", err)
	}
}

// translationReplyClient uses the same JSON decoding as the NATS transport.
type translationReplyClient struct {
	messagingtest.RecordingClient
	data []byte
}

func (client *translationReplyClient) Request(_ context.Context, _ string, _ any, reply any) error {
	return json.Unmarshal(client.data, reply)
}

func TestMalformedNATSTranslationPreservesStoredCaption(t *testing.T) {
	store := mustCaptionTranslationStore(t)
	client := &translationReplyClient{
		data: []byte(`{"value":"first","value":"second","model":"Helsinki-NLP/opus-mt"}`),
	}
	manager := &scanManager{store: store, places: &cityIndex{messaging: client}}
	_ = manager.translateCaption(t.Context(), "/cats.jpg", "A small cat", true)

	var saved string
	if err := store.db.QueryRowContext(t.Context(), `SELECT caption FROM media_caption_translations
		WHERE path='/cats.jpg' AND language='uk'`).Scan(&saved); err != nil {
		t.Fatal(err)
	}
	if saved != "Маленький кіт" {
		t.Fatalf("malformed reply replaced the stored caption with %q", saved)
	}
}
