package httpf

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// ErrJSONMultipleValues is returned when a request body contains more than one JSON value.
var ErrJSONMultipleValues = errors.New("JSON request body contains multiple values")

// DecodeJSON decodes the one JSON value body holds into destination, with encoding/json's rules,
// so an unknown field passes. It returns an error when body is empty, malformed, or holds a second
// value. The handler still validates destination and writes the error response.
//
//	var request requestCreate
//	if err := httpf.DecodeJSON(r.Body, &request); err != nil {
//		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
//		return
//	}
func DecodeJSON(body io.Reader, destination any) error {
	return decodeOneJSON(json.NewDecoder(body), destination)
}

// DecodeClosedJSON decodes as [DecodeJSON] does, and also returns an error when body holds a field
// destination does not declare, at any depth. Use it where a field dropped in silence is lost for
// good, such as a write its caller cannot send again.
//
// Only a struct is closed. A map takes any key, and a value that decodes itself, such as a
// [json.RawMessage], keeps its own rules.
func DecodeClosedJSON(body io.Reader, destination any) error {
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()

	return decodeOneJSON(decoder, destination)
}

// decodeOneJSON decodes the next value of decoder into destination, and returns an error when
// another value follows it.
func decodeOneJSON(decoder *json.Decoder, destination any) error {
	err := decoder.Decode(destination)
	if err != nil {
		return fmt.Errorf("decode JSON request body: %w", err)
	}

	// A body holding nothing past the first value ends in io.EOF. A raw message takes a second value
	// of any kind: an empty struct refuses a scalar, and every field once the decoder is closed.
	var second json.RawMessage

	err = decoder.Decode(&second)

	switch {
	case errors.Is(err, io.EOF):
		return nil
	case err == nil:
		return ErrJSONMultipleValues
	default:
		return fmt.Errorf("decode JSON request body: %w", err)
	}
}
