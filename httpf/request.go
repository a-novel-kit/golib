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
	decoder := json.NewDecoder(body)

	err := decoder.Decode(destination)
	if err != nil {
		return fmt.Errorf("decode JSON request body: %w", err)
	}

	// A body holding nothing past the first value ends in io.EOF. A raw message takes a second value
	// of any kind: an empty struct refuses a scalar.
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

// DecodeClosedJSON decodes as [DecodeJSON] does, and also returns an error when body holds a name
// destination does not declare, spelled exactly, or holds one name of an object twice, at any depth.
// Use it where a value dropped in silence is lost for good, such as a write its caller cannot send
// again.
//
// Only a struct declares its names. A map takes any name, once, and a value that decodes itself, such
// as a [json.RawMessage], keeps its own rules.
func DecodeClosedJSON(body io.Reader, destination any) error {
	return DecodeJSON(body, &closedBody{destination: destination})
}

// closedBody decodes itself into destination by [closedRules]. [DecodeJSON] still reads the body and
// names its errors.
type closedBody struct {
	destination any
}

func (body *closedBody) UnmarshalJSON(data []byte) error {
	err := jsonv2.Unmarshal(data, body.destination, closedRules)
	// Unwrapped, it would become a [json.SyntaxError] that no longer says which name repeats.
	if errors.Is(err, jsontext.ErrDuplicateName) {
		return fmt.Errorf("json: %w", err)
	}

	return err
}

// closedRules is encoding/json's rules, except that a struct takes the names it declares alone, spelled
// exactly, and that no object repeats a name.
var closedRules = jsonv2.JoinOptions(
	json.DefaultOptionsV1(),
	jsonv2.MatchCaseInsensitiveNames(false),
	jsonv2.RejectUnknownMembers(true),
	jsontext.AllowDuplicateNames(false),
	jsonv2.WithUnmarshalers(jsonv2.JoinUnmarshalers(
		jsonv2.UnmarshalFromFunc(unmarshalOwnRules[json.Unmarshaler]),
		jsonv2.UnmarshalFromFunc(unmarshalOwnRules[jsonv2.UnmarshalerFrom]),
	)),
	// Legacy errors come with a check of all the data first, which refuses a name repeated inside a raw
	// message. The decoder that holds the body turns these errors into legacy ones.
	json.ReportErrorsWithLegacySemantics(false),
)

// unmarshalOwnRules lets a value that decodes itself match and repeat names as encoding/json does,
// whichever interface it does so through. Only an object or an array holds names. Any other value takes
// the default path, as a map key must: the decoder refuses a change of rules where it expects a name.
func unmarshalOwnRules[Value any](decoder *jsontext.Decoder, value Value) error {
	kind := decoder.PeekKind()
	if kind != jsontext.KindBeginObject && kind != jsontext.KindBeginArray {
		return errors.ErrUnsupported
	}

	return jsonv2.UnmarshalDecode(decoder, value,
		jsonv2.MatchCaseInsensitiveNames(true),
		jsontext.AllowDuplicateNames(true),
		jsonv2.WithUnmarshalers(nil),
	)
}
