package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// decodeJSONRequest applies a transport limit and accepts exactly one JSON
// value. Feature handlers retain ownership of shape and semantic validation.
func decodeJSONRequest(w http.ResponseWriter, r *http.Request, maximumBytes int64, target any, disallowUnknown bool) error {
	r.Body = http.MaxBytesReader(w, r.Body, maximumBytes)
	decoder := json.NewDecoder(r.Body)
	if disallowUnknown {
		decoder.DisallowUnknownFields()
	}
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("request contains multiple JSON values")
		}
		return err
	}
	return nil
}
