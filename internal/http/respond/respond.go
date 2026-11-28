package respond

import (
	"encoding/json"
	"net/http"
)

// RequestIDHeader is the HTTP header carrying request correlation IDs.
const RequestIDHeader = "X-Request-Id"

// JSON writes payload serialized as JSON with status HTTP code.
func JSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
