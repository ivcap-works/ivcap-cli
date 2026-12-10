// Copyright 2026 Commonwealth Scientific and Industrial Research Organisation (CSIRO) ABN 41 687 119 230
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	adpt "github.com/ivcap-works/ivcap-cli/pkg/adapter"
	"go.uber.org/zap"
)

func TestAuthErrorHint(t *testing.T) {
	saved := sentProjectHeader
	sentProjectHeader = false
	t.Cleanup(func() { sentProjectHeader = saved })

	wrap := func(err error) error { return fmt.Errorf("failed in retry http do request: %w", err) }
	cases := []struct {
		name string
		err  error
		want string // "" means no hint
	}{
		{"403", wrap(&adpt.ApiError{StatusCode: http.StatusForbidden}), "you may not do this"},
		{"401", wrap(&adpt.UnauthorizedError{}), "session may have expired"},
		{"500", wrap(&adpt.ApiError{StatusCode: http.StatusInternalServerError}), ""},
		{"other error", errors.New("boom"), ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := authErrorHint(c.err)
			if c.want == "" && got != "" {
				t.Fatalf("hint = %q, want none", got)
			}
			if c.want != "" && !strings.Contains(got, c.want) {
				t.Fatalf("hint = %q, want it to contain %q", got, c.want)
			}
			if c.name == "403" && strings.Contains(got, "login") {
				t.Fatalf("403 hint must not ask to log in again: %q", got)
			}
		})
	}
}

func TestPrintErrorOneBlankLineBeforeHint(t *testing.T) {
	saved := sentProjectHeader
	sentProjectHeader = false
	t.Cleanup(func() { sentProjectHeader = saved })

	// The API sends the body with a trailing newline, and ApiError prints the body.
	resp := &http.Response{StatusCode: http.StatusForbidden, Header: http.Header{}}
	pyld := adpt.ToPayload([]byte(`{"message":"not allowed"}`+"\n"), resp, zap.NewNop())
	err := fmt.Errorf("failed in retry http do request: %w",
		&adpt.ApiError{StatusCode: http.StatusForbidden, Payload: pyld})

	var out bytes.Buffer
	printError(&out, err)
	got := out.String()
	if strings.Contains(got, "\n\n\n") {
		t.Fatalf("more than one blank line:\n%s", got)
	}
	if !strings.Contains(got, "not allowed\"}\n\nYou are logged in") {
		t.Fatalf("want one blank line between error and hint:\n%s", got)
	}
}
