package main

import (
	"encoding/base64"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxLocalEmbeddingText    = 2048
	maxLocalEmbeddingItems   = 10001
	maxLocalTranslationRunes = 4000
	maxLocalTranslationBytes = maxLocalTranslationRunes * utf8.UTFMax
)

// validAIText accepts bounded UTF-8 data with the whitespace used by prose.
func validAIText(value string, maxBytes int) bool {
	return len(value) <= maxBytes && strings.TrimSpace(value) != "" && safeAITextEncoding(value)
}

// safeAITextEncoding rejects malformed text and control characters other than prose whitespace.
func safeAITextEncoding(value string) bool {
	return utf8.ValidString(value) && !strings.ContainsFunc(value, func(r rune) bool {
		return unicode.IsControl(r) && r != '\t' && r != '\r' && r != '\n'
	})
}

// validLocalTranslationText applies the local tokenizer's character and byte bounds.
func validLocalTranslationText(value string) bool {
	return validAIText(value, maxLocalTranslationBytes) && utf8.RuneCountInString(value) <= maxLocalTranslationRunes
}

// validTranslationLanguage accepts only the languages available in Moments.
func validTranslationLanguage(language string) bool {
	return language == "en" || language == "uk" || language == "da"
}

// validLocalEmbeddingInput validates the model and text passed over NATS or stdin.
func validLocalEmbeddingInput(model string, texts []string) bool {
	if (model != "e5" && model != "embeddinggemma") || len(texts) == 0 || len(texts) > maxLocalEmbeddingItems {
		return false
	}
	for _, value := range texts {
		if !validAIText(value, maxLocalEmbeddingText) {
			return false
		}
	}
	return true
}

// validCaptionGrant accepts the fixed-size opaque URL-safe grant used by File Service.
func validCaptionGrant(grant string) bool {
	if len(grant) != 43 {
		return false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(grant)
	return err == nil && len(decoded) == 32
}

var errInvalidAIInput = errors.New("invalid model input")
