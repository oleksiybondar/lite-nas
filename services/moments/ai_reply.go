package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"unicode/utf8"
)

var errInvalidAIReply = errors.New("invalid Moments AI worker reply")

// decodeAIReply accepts one bounded UTF-8 object with distinct fields and a
// known reply schema. It keeps payloads and worker messages out of errors.
func decodeAIReply(data []byte, limit int, output any, allowedFields ...string) error {
	if len(data) > limit || !utf8.Valid(data) {
		return errInvalidAIReply
	}
	reader := json.NewDecoder(bytes.NewReader(data))
	token, err := reader.Token()
	if err != nil || token != json.Delim('{') {
		return errInvalidAIReply
	}
	fields := make(map[string]bool)
	for reader.More() {
		token, err := reader.Token()
		key, ok := token.(string)
		if err != nil || !ok || fields[key] || !slices.Contains(allowedFields, key) {
			return errInvalidAIReply
		}
		fields[key] = true
		var field json.RawMessage
		if reader.Decode(&field) != nil {
			return errInvalidAIReply
		}
	}
	token, err = reader.Token()
	if err != nil || token != json.Delim('}') || reader.Decode(new(any)) != io.EOF {
		return errInvalidAIReply
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(output); err != nil {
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
	if err := decodeAIReply(data, 4096, &wire, "caption", "grant_rejected"); err != nil || wire.Caption == nil {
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
	if err := decodeAIReply(data, 128, &wire, "language"); err != nil || !validTranslationLanguage(wire.Language) {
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
	if err := decodeAIReply(data, 32<<10, &wire, "value", "model"); err != nil || !validLocalTranslationText(wire.Value) || wire.Model != localTranslationModel {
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
	if err := decodeAIReply(data, limit, &wire, "vectors", "error"); err != nil || wire.Error != "" || wire.Vectors == nil {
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
	if err := decodeAIReply(data, 512<<10, &wire, "path", "mediaType", "contentType", "width", "height", "location", "tags"); err != nil {
		return errInvalidAIReply
	}
	metadata, err := validateSourceMetadata(sourceMetadata(wire))
	if err != nil {
		return errInvalidAIReply
	}
	*reply = metadata
	return nil
}
