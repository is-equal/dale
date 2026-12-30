// Package store writes documents as compressed JSON with a hash, and reads them back.
package store

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
)

// ErrChanged is for bytes that do not have the hash of Pack.
var ErrChanged = errors.New("the content changed")

// Pack gives the compressed documents and their hash.
func Pack(documents []string) ([]byte, [sha256.Size]byte, error) {
	var packed bytes.Buffer
	compressor := gzip.NewWriter(&packed)
	err := errors.Join(json.NewEncoder(compressor).Encode(documents), compressor.Close())
	return packed.Bytes(), sha256.Sum256(packed.Bytes()), err
}

// Unpack gives the documents of Pack.
func Unpack(packed []byte, hash [sha256.Size]byte) ([]string, error) {
	if sha256.Sum256(packed) != hash {
		return nil, ErrChanged
	}
	reader, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, err
	}
	var documents []string
	return documents, json.NewDecoder(reader).Decode(&documents)
}
