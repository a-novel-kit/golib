package httpf_test

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/a-novel-kit/golib/httpf"
)

func TestDecodeJSON(t *testing.T) {
	t.Parallel()

	type request struct {
		Name string `json:"name"`
	}

	testCases := []struct {
		name string

		body string

		expect    request
		expectErr bool
		errorIs   error
	}{
		{
			name: "Success/Whitespace",
			body: " \n{\"name\":\"Ada\"}\t ",

			expect: request{Name: "Ada"},
		},
		{
			name:   "Success/UnknownField",
			body:   `{"name":"Ada","extra":true}`,
			expect: request{Name: "Ada"},
		},
		{
			name: "Success/Null",
			body: "null",
		},
		{
			name:      "Error/Empty",
			body:      "  \n\t",
			expectErr: true,
		},
		{
			name:      "Error/Malformed",
			body:      `{"name":}`,
			expectErr: true,
		},
		{
			name:      "Error/CutShort",
			body:      `{"name":`,
			expectErr: true,
			errorIs:   io.ErrUnexpectedEOF,
		},
		{
			name:      "Error/SecondValueCutShort",
			body:      `{} {"name":`,
			expectErr: true,
			errorIs:   io.ErrUnexpectedEOF,
		},
		{
			name:      "Error/SecondValue",
			body:      `{"name":"Ada"} {"name":"Grace"}`,
			expectErr: true,
			errorIs:   httpf.ErrJSONMultipleValues,
		},
		{
			// A second value counts whatever its kind, not only one destination could hold.
			name:      "Error/SecondScalar",
			body:      `{"name":"Ada"} 5`,
			expectErr: true,
			errorIs:   httpf.ErrJSONMultipleValues,
		},
		{
			name:      "Error/TrailingGarbage",
			body:      `{"name":"Ada"} garbage`,
			expectErr: true,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var got request

			err := httpf.DecodeJSON(strings.NewReader(testCase.body), &got)
			if testCase.expectErr {
				require.Error(t, err)

				if testCase.errorIs != nil {
					require.ErrorIs(t, err, testCase.errorIs)
				}

				return
			}

			require.NoError(t, err)
			require.Equal(t, testCase.expect, got)
		})
	}

	t.Run("Error/BodyLimit", func(t *testing.T) {
		t.Parallel()

		recorder := httptest.NewRecorder()
		body := http.MaxBytesReader(recorder, io.NopCloser(strings.NewReader(`{"name":"Ada"} {"name":"Grace"}`)), 16)

		t.Cleanup(func() { require.NoError(t, body.Close()) })

		var request struct {
			Name string `json:"name"`
		}

		err := httpf.DecodeJSON(body, &request)

		var limitErr *http.MaxBytesError
		require.ErrorAs(t, err, &limitErr)
	})
}

// streamedValue decodes itself from the stream alone, and keeps its JSON as it is.
type streamedValue string

func (value *streamedValue) UnmarshalJSONFrom(decoder *jsontext.Decoder) error {
	raw, err := decoder.ReadValue()
	*value = streamedValue(raw)

	return err
}

// streamedAuthor decodes itself from the stream alone, into a struct of its own.
type streamedAuthor string

func (author *streamedAuthor) UnmarshalJSONFrom(decoder *jsontext.Decoder) error {
	var own struct {
		Name string `json:"name"`
	}

	err := jsonv2.UnmarshalDecode(decoder, &own)
	*author = streamedAuthor(own.Name)

	return err
}

func TestDecodeClosedJSON(t *testing.T) {
	t.Parallel()

	type author struct {
		Name string `json:"name"`
	}

	type request struct {
		Name    string                   `json:"name"`
		Title   *string                  `json:"title"`
		Author  author                   `json:"author"`
		Editors []author                 `json:"editors"`
		Labels  map[string]bool          `json:"labels"`
		Roles   map[string]author        `json:"roles"`
		Days    map[time.Time]int        `json:"days"`
		Schema  json.RawMessage          `json:"schema"`
		Streams map[string]streamedValue `json:"streams"`
		Guest   streamedAuthor           `json:"guest"`
	}

	testCases := []struct {
		name string

		body string

		expect        request
		expectErr     bool
		errorIs       error
		errorContains string
	}{
		{
			name: "Success",
			body: `{"name":"Ada","author":{"name":"Grace"}}`,

			expect: request{Name: "Ada", Author: author{Name: "Grace"}},
		},
		{
			// Each object has names of its own, and a name can equal a value or the name of another object.
			name: "Success/SameNameInOtherObjects",
			body: `{"name":"name","title":"name","author":{"name":"name"},"editors":[{"name":"Ada"},{"name":"Ada"}],` +
				`"roles":{"name":{"name":"Ada"},"title":{"name":"Ada"}}}`,

			expect: request{
				Name:    "name",
				Title:   new("name"),
				Author:  author{Name: "name"},
				Editors: []author{{Name: "Ada"}, {Name: "Ada"}},
				Roles:   map[string]author{"name": {Name: "Ada"}, "title": {Name: "Ada"}},
			},
		},
		{
			// A map and a value that decodes itself declare no field to hold a key against.
			name: "Success/OpenValues",
			body: `{"labels":{"any":true},"schema":{"any":1,"any":2,"Any":"\ud800"},` +
				`"streams":{"object":{"any":1,"any":2},"array":[{"any":1,"any":2}]},"guest":{"Name":"Ada","name":"Grace"}}`,

			expect: request{
				Labels:  map[string]bool{"any": true},
				Schema:  json.RawMessage(`{"any":1,"any":2,"Any":"\ud800"}`),
				Streams: map[string]streamedValue{"object": `{"any":1,"any":2}`, "array": `[{"any":1,"any":2}]`},
				Guest:   "Grace",
			},
		},
		{
			// A key can decode itself too.
			name: "Success/KeyDecodesItself",
			body: `{"days":{"2026-01-01T00:00:00Z":1}}`,

			expect: request{Days: map[time.Time]int{time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC): 1}},
		},
		{
			name:          "Error/UnknownField",
			body:          `{"name":"Ada","extra":true}`,
			expectErr:     true,
			errorContains: `unknown field "extra"`,
		},
		{
			name:          "Error/NestedUnknownField",
			body:          `{"author":{"name":"Grace","extra":true}}`,
			expectErr:     true,
			errorContains: `unknown field "extra"`,
		},
		{
			// A streamed value reads from this decoder, which still refuses an unknown field.
			name:          "Error/StreamedUnknownField",
			body:          `{"guest":{"name":"Grace","extra":true}}`,
			expectErr:     true,
			errorContains: `unknown field "extra"`,
		},
		{
			// The standard decoder matches a name in any case, so the second value would replace the first.
			name:          "Error/OtherCase",
			body:          `{"schema":{"any":1},"Schema":{}}`,
			expectErr:     true,
			errorContains: `unknown field "Schema"`,
		},
		{
			name:          "Error/NestedOtherCase",
			body:          `{"author":{"Name":"Grace"}}`,
			expectErr:     true,
			errorContains: `unknown field "Name"`,
		},
		{
			name:      "Error/RepeatedName",
			body:      `{"schema":{"any":1},"schema":{}}`,
			expectErr: true,
			errorIs:   jsontext.ErrDuplicateName,
		},
		{
			name:      "Error/RepeatedNameEscaped",
			body:      `{"schema":{"any":1},"sch\u0065ma":{}}`,
			expectErr: true,
			errorIs:   jsontext.ErrDuplicateName,
		},
		{
			name:      "Error/RepeatedPointer",
			body:      `{"title":"Countess","title":null}`,
			expectErr: true,
			errorIs:   jsontext.ErrDuplicateName,
		},
		{
			name:      "Error/NestedRepeatedName",
			body:      `{"author":{"name":"Grace","name":"Ada"}}`,
			expectErr: true,
			errorIs:   jsontext.ErrDuplicateName,
		},
		{
			name:      "Error/RepeatedNameInArray",
			body:      `{"editors":[{"name":"Ada"},{"name":"Grace","name":"Ada"}]}`,
			expectErr: true,
			errorIs:   jsontext.ErrDuplicateName,
		},
		{
			name:      "Error/RepeatedKey",
			body:      `{"roles":{"lead":{"name":"Grace"},"lead":{"name":"Ada"}}}`,
			expectErr: true,
			errorIs:   jsontext.ErrDuplicateName,
		},
		{
			name:      "Error/RepeatedKeyDecodesItself",
			body:      `{"days":{"2026-01-01T00:00:00Z":1,"2026-01-01T00:00:00Z":2}}`,
			expectErr: true,
			errorIs:   jsontext.ErrDuplicateName,
		},
		{
			name:      "Error/CutShort",
			body:      `{"name":`,
			expectErr: true,
			errorIs:   io.ErrUnexpectedEOF,
		},
		{
			name:      "Error/SecondValueCutShort",
			body:      `{} {"name":`,
			expectErr: true,
			errorIs:   io.ErrUnexpectedEOF,
		},
		{
			name:          "Error/WrongType",
			body:          `{"author":{"name":1}}`,
			expectErr:     true,
			errorContains: "cannot unmarshal number",
		},
		{
			// The second value is refused as a second value, not for the fields it holds.
			name:      "Error/SecondValue",
			body:      `{"name":"Ada"} {"extra":true}`,
			expectErr: true,
			errorIs:   httpf.ErrJSONMultipleValues,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var got request

			err := httpf.DecodeClosedJSON(strings.NewReader(testCase.body), &got)
			if testCase.expectErr {
				require.Error(t, err)
				require.ErrorContains(t, err, testCase.errorContains)

				if testCase.errorIs != nil {
					require.ErrorIs(t, err, testCase.errorIs)
				}

				return
			}

			require.NoError(t, err)
			require.Equal(t, testCase.expect, got)
		})
	}

	t.Run("Error/BodyLimit", func(t *testing.T) {
		t.Parallel()

		recorder := httptest.NewRecorder()
		body := http.MaxBytesReader(recorder, io.NopCloser(strings.NewReader(`{"name":"Ada","schema":{}}`)), 16)

		t.Cleanup(func() { require.NoError(t, body.Close()) })

		var got request

		err := httpf.DecodeClosedJSON(body, &got)

		var limitErr *http.MaxBytesError
		require.ErrorAs(t, err, &limitErr)
	})
}

func BenchmarkDecodeClosedJSON(b *testing.B) {
	type request struct {
		Flat   map[string]int            `json:"flat"`
		Nested map[string]map[string]int `json:"nested"`
		Raw    json.RawMessage           `json:"raw"`
	}

	names := func(count int) string {
		var object strings.Builder

		for index := range count {
			fmt.Fprintf(&object, `,"%05d":1`, index)
		}

		return "{" + object.String()[1:] + "}"
	}

	// Each size doubles the one before it, and so should the memory of a decode.
	for _, count := range []int{1024, 2048, 4096} {
		bodies := map[string]string{
			"Flat": `{"flat":` + names(count) + `}`,
			// Every nested name sits under a parent name as long as they are many.
			"Nested": `{"nested":{"` + strings.Repeat("a", count) + `":` + names(count) + `}}`,
			"Raw":    `{"raw":` + names(count) + `}`,
		}

		for _, name := range slices.Sorted(maps.Keys(bodies)) {
			b.Run(fmt.Sprintf("%s/%d", name, count), func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(len(bodies[name])))

				for b.Loop() {
					var got request

					err := httpf.DecodeClosedJSON(strings.NewReader(bodies[name]), &got)
					require.NoError(b, err)
				}
			})
		}
	}
}
