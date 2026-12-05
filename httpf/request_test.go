package httpf_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
			body:      `{"name":`,
			expectErr: true,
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

func TestDecodeClosedJSON(t *testing.T) {
	t.Parallel()

	type author struct {
		Name string `json:"name"`
	}

	type request struct {
		Name   string          `json:"name"`
		Author author          `json:"author"`
		Labels map[string]bool `json:"labels"`
		Schema json.RawMessage `json:"schema"`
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
			// A map and a value that decodes itself declare no field to hold a key against.
			name: "Success/OpenValues",
			body: `{"labels":{"any":true},"schema":{"any":1}}`,

			expect: request{Labels: map[string]bool{"any": true}, Schema: json.RawMessage(`{"any":1}`)},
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
}
