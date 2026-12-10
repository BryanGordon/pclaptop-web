package httpapi

import (
	"encoding/json"
	"net/http"
)

// Response envelopes. Every endpoint answers with one of these shapes, which is
// exactly what @pclaptop/contracts validates:
//
//	{ "data": [ ... ], "meta": { "count": 2 } }   list
//	{ "data": { ... } }                           single item
//	{ "error": { "code": "...", "message": "..." } } failure
type (
	listResponse[T any] struct {
		Data []T  `json:"data"`
		Meta meta `json:"meta"`
	}
	itemResponse[T any] struct {
		Data T `json:"data"`
	}
	meta struct {
		Count int `json:"count"`
	}
	errorBody struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	errorResponse struct {
		Error errorBody `json:"error"`
	}
)

// Error codes. They are part of the contract, so clients switch on these, never
// on the message text.
const (
	codeInvalidQuery         = "invalid_query"
	codeInvalidBody          = "invalid_body"
	codeNotFound             = "not_found"
	codeMethodNotAllowed     = "method_not_allowed"
	codeConflict             = "conflict"
	codePayloadTooLarge      = "payload_too_large"
	codeUnsupportedMediaType = "unsupported_media_type"
	codeInvalidCredentials   = "invalid_credentials"
	codeUnauthenticated      = "unauthenticated"
	codeAuthUnavailable      = "auth_unavailable"
	codeInternal             = "internal"
)

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	// The payloads are our own structs; an encoding failure would mean a
	// programming error no client response could repair.
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorResponse{Error: errorBody{Code: code, Message: message}})
}
