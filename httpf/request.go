package httpf

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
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
	return decodeOneJSON(json.NewDecoder(body).Decode, destination)
}

// DecodeClosedJSON decodes as [DecodeJSON] does, and also returns an error when body holds a name
// destination does not declare, spelled exactly, or holds one name of an object twice, at any depth.
// Use it where a value dropped in silence is lost for good, such as a write its caller cannot send
// again.
//
// Only a struct declares its names. A map takes any name, once, and a value that decodes itself, such
// as a [json.RawMessage], keeps its own rules.
func DecodeClosedJSON(body io.Reader, destination any) error {
	options := jsonv2.JoinOptions(
		json.DefaultOptionsV1(),
		jsonv2.MatchCaseInsensitiveNames(false),
		jsonv2.RejectUnknownMembers(true),
		jsonv2.WithUnmarshalers(jsonv2.UnmarshalFromFunc(refuseRepeatedName())),
	)
	decoder := jsontext.NewDecoder(body, options)

	return decodeOneJSON(func(destination any) error {
		return jsonv2.UnmarshalDecode(decoder, destination, options)
	}, destination)
}

// refuseRepeatedName returns a hook that runs before each value the destination declares, decodes
// none itself, and fails at the second value of one name.
//
// Turning [jsontext.AllowDuplicateNames] off would also refuse the names repeated inside a raw message,
// which keeps its own rules, and track every name it holds.
func refuseRepeatedName() func(*jsontext.Decoder, any) error {
	offsets := map[jsontext.Pointer]int64{}

	return func(decoder *jsontext.Decoder, _ any) error {
		// An object counts its names and its values, so an odd length means a value comes next. The body,
		// an item of an array and a name itself go by no name.
		kind, length := decoder.StackIndex(decoder.StackDepth())
		if kind != jsontext.KindBeginObject || length%2 == 0 {
			return errors.ErrUnsupported
		}

		// A pointer and the value it points to run the hook at one offset.
		place, offset := decoder.StackPointer(), decoder.InputOffset()

		first, isDecoded := offsets[place]
		if isDecoded && first != offset {
			return jsontext.ErrDuplicateName
		}

		offsets[place] = offset

		return errors.ErrUnsupported
	}
}

// decodeOneJSON decodes the next value of a body into destination with decode, and returns an error
// when another value follows it.
func decodeOneJSON(decode func(destination any) error, destination any) error {
	err := decode(destination)
	if err != nil {
		return fmt.Errorf("decode JSON request body: %w", err)
	}

	// A body holding nothing past the first value ends in io.EOF. A raw message takes a second value
	// of any kind: an empty struct refuses a scalar, and every field once the decoder is closed.
	var second json.RawMessage

	err = decode(&second)

	switch {
	case errors.Is(err, io.EOF):
		return nil
	case err == nil:
		return ErrJSONMultipleValues
	default:
		return fmt.Errorf("decode JSON request body: %w", err)
	}
}
