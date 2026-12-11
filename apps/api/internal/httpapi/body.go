package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
)

// maxBodyBytes caps a request body. The only body this API still reads is a
// login; a megabyte leaves room for a generous payload and still keeps a stray
// upload from exhausting memory.
const maxBodyBytes = 1 << 20

// readJSONBody reads the request body as JSON, enforcing the media type and the
// size cap. It returns the raw bytes so the caller validates exactly what the
// client sent, before any decoding can hide a mistake.
func readJSONBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	if !hasJSONMediaType(r.Header.Get("Content-Type")) {
		writeError(w, http.StatusUnsupportedMediaType, codeUnsupportedMediaType,
			"the body must be sent as application/json")
		return nil, false
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, codePayloadTooLarge,
			fmt.Sprintf("the body must not exceed %d bytes", maxBodyBytes))
		return nil, false
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidBody, "the body could not be read")
		return nil, false
	}
	if len(bytes.TrimSpace(body)) == 0 {
		writeError(w, http.StatusBadRequest, codeInvalidBody, "the body must not be empty")
		return nil, false
	}
	return body, true
}

// hasJSONMediaType accepts application/json with or without parameters, which is
// what fetch and curl send for a JSON body. Any other type is a client bug worth
// naming instead of guessing around.
func hasJSONMediaType(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	return mediaType == "application/json"
}

// decodeJSON turns the body into T strictly: an unknown field is an error and
// trailing content means the client sent two documents.
func decodeJSON[T any](body []byte) (T, error) {
	var value T
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&value); err != nil {
		return value, fmt.Errorf("the body is not a valid document: %w", err)
	}
	var trailing json.RawMessage
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return value, errors.New("the body must hold exactly one JSON document")
	}
	return value, nil
}
