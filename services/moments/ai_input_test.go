package main

import (
	"testing"
)

func TestAITextEncodingAcceptsPlainProse(t *testing.T) {
	value := "Olena's <photo> & the $5 ticket\nКиїв • København"
	if !validAIText(value, 2048) {
		t.Fatal("ordinary prose was rejected")
	}
}

func TestAITextEncodingRejectsInvalidInput(t *testing.T) {
	for name, value := range map[string]string{
		"invalid UTF-8": string([]byte{0xff}),
		"control":       "photo\x1b",
		"NUL":           "photo\x00",
	} {
		t.Run(name, func(t *testing.T) {
			if validAIText(value, 2048) {
				t.Fatal("invalid text was accepted")
			}
		})
	}
}

func TestTranslationIdentifiersRejectUnknownField(t *testing.T) {
	if table, _ := translationIdentifiers("unknown field"); table != "" {
		t.Fatalf("unexpected table %q", table)
	}
}

func TestLocalModelDoesNotAcceptUnknownEmbeddingModel(t *testing.T) {
	if validLocalEmbeddingInput("unknown model", []string{"query: sky"}) {
		t.Fatal("unknown model was accepted")
	}
}
