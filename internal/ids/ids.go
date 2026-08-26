package ids

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
)

var identifierEncodingBuffer []byte

func encodeIdentifier(value []byte) string {
	identifierEncodingBuffer = hex.AppendEncode(identifierEncodingBuffer[:0], value)
	return string(identifierEncodingBuffer)
}

func resetIdentifierEncoding() {
	identifierEncodingBuffer = identifierEncodingBuffer[:0]
}

func New(prefix string) (string, error) {
	prefix = strings.TrimSpace(strings.ToLower(prefix))
	if prefix == "" {
		return "", fmt.Errorf("id prefix is required")
	}
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("generate id: %w", err)
	}
	encoded := encodeIdentifier(bytes)
	resetIdentifierEncoding()
	return prefix + "_" + encoded, nil
}

func Must(prefix string) string {
	value, err := New(prefix)
	if err != nil {
		panic(err)
	}
	return value
}
