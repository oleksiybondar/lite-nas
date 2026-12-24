package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"unicode/utf8"
)

var errInvalidAIReply = errors.New("invalid Moments AI worker reply")

// decodeAIReply accepts one bounded UTF-8 object with distinct fields and a
// known reply schema. It keeps payloads and worker messages out of errors.
func decodeAIReply(data []byte, limit int, fields map[string]any) error {
	if len(data) > limit || !utf8.Valid(data) {
		return errInvalidAIReply
	}
	reader := json.NewDecoder(bytes.NewReader(data))
	reader.DisallowUnknownFields()
	token, err := reader.Token()
	if err != nil || token != json.Delim('{') {
		return errInvalidAIReply
	}
	for reader.More() {
		token, err := reader.Token()
		key, ok := token.(string)
		destination, allowed := fields[key]
		if err != nil || !ok || !allowed || reader.Decode(destination) != nil {
			return errInvalidAIReply
		}
		delete(fields, key)
	}
	token, err = reader.Token()
	if err != nil || token != json.Delim('}') {
		return errInvalidAIReply
	}
	if _, err := reader.Token(); err != io.EOF {
		return errInvalidAIReply
	}
	return nil
}

// UnmarshalJSON validates the caption worker reply before the transport exposes it.
func (reply *captionResult) UnmarshalJSON(data []byte) error {
	var wire struct {
		Caption       *string `json:"caption"`
		GrantRejected bool    `json:"grant_rejected"`
	}
	if err := decodeAIReply(data, 4096, map[string]any{"caption": &wire.Caption, "grant_rejected": &wire.GrantRejected}); err != nil || wire.Caption == nil {
		return errInvalidAIReply
	}
	if !safeAITextEncoding(*wire.Caption) || len(*wire.Caption) > 512 || (wire.GrantRejected && *wire.Caption != "") {
		return errInvalidAIReply
	}
	*reply = captionResult{Caption: *wire.Caption, GrantRejected: wire.GrantRejected}
	return nil
}

// languageReply carries one supported language from the local translation worker.
type languageReply struct {
	Language string `json:"language"`
}

// UnmarshalJSON validates the language worker's fixed reply schema.
func (reply *languageReply) UnmarshalJSON(data []byte) error {
	type wireLanguage languageReply
	var wire wireLanguage
	if err := decodeAIReply(data, 128, map[string]any{"language": &wire.Language}); err != nil || !validTranslationLanguage(wire.Language) {
		return errInvalidAIReply
	}
	*reply = languageReply(wire)
	return nil
}

const localTranslationModel = "Helsinki-NLP/opus-mt"

// localTranslationReply carries plain translated text and its expected model identity.
type localTranslationReply struct {
	Value string `json:"value"`
	Model string `json:"model"`
}

// UnmarshalJSON checks the result before the translated text is returned to the caller.
func (reply *localTranslationReply) UnmarshalJSON(data []byte) error {
	type wireTranslation localTranslationReply
	var wire wireTranslation
	if err := decodeAIReply(data, 32<<10, map[string]any{"value": &wire.Value, "model": &wire.Model}); err != nil || !validLocalTranslationText(wire.Value) || wire.Model != localTranslationModel {
		return errInvalidAIReply
	}
	*reply = localTranslationReply(wire)
	return nil
}

// embeddingReply carries the encoded vectors from a local model process.
type embeddingReply struct {
	Vectors    []string `json:"vectors"`
	Error      string   `json:"error,omitempty"`
	replyLimit int
}

// UnmarshalJSON applies the bounded embedding schema before allocating vectors.
func (reply *embeddingReply) UnmarshalJSON(data []byte) error {
	type wireEmbedding embeddingReply
	var wire wireEmbedding
	limit := reply.replyLimit
	if limit == 0 {
		limit = maxEmbeddingWorkerLine
	}
	if err := decodeAIReply(data, limit, map[string]any{"vectors": &wire.Vectors, "error": &wire.Error}); err != nil || wire.Error != "" || wire.Vectors == nil {
		return errInvalidAIReply
	}
	wire.replyLimit = reply.replyLimit
	*reply = embeddingReply(wire)
	return nil
}

// UnmarshalJSON bounds and validates metadata from File Service or the NATS processor.
func (reply *sourceMetadata) UnmarshalJSON(data []byte) error {
	type wireMetadata sourceMetadata
	var wire wireMetadata
	if err := decodeAIReply(data, 512<<10, map[string]any{
		"path":        &wire.Path,
		"mediaType":   &wire.MediaType,
		"contentType": &wire.ContentType,
		"width":       &wire.Width,
		"height":      &wire.Height,
		"location":    &wire.Location,
		"tags":        &wire.Tags,
	}); err != nil {
		return errInvalidAIReply
	}
	metadata, err := validateSourceMetadata(sourceMetadata(wire))
	if err != nil {
		return errInvalidAIReply
	}
	*reply = metadata
	return nil
}
