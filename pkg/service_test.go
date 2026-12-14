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

package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/ivcap-works/ivcap-cli/pkg/adapter"
	log "go.uber.org/zap"
)

const testServiceID = "urn:ivcap:service:00000000-0000-0000-0000-000000000001"

type serviceRequest struct {
	method, path, query string
	body                map[string]any
}

// serviceServer replies to every request with status and body, and records
// the requests it gets.
func serviceServer(t *testing.T, status int, body string) (*adapter.Adapter, *[]serviceRequest, *atomic.Int32) {
	t.Helper()
	var reqs []serviceRequest
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		b, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		reqs = append(reqs, serviceRequest{r.Method, r.URL.Path, r.URL.RawQuery, m})
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	ad := adapter.RestAdapter(adapter.WithConnContext(&adapter.ConnectionCtxt{URL: srv.URL, TimeoutSec: 5}))
	return &ad, &reqs, &calls
}

func TestServiceRequestsWithoutNameAreNotSent(t *testing.T) {
	adp, _, calls := serviceServer(t, http.StatusOK, `{}`)
	ctx, logger := context.Background(), log.NewNop()

	_, err := CreateServiceRaw(ctx, &ServiceCreateRequestBody{ID: testServiceID}, adp, logger)
	if !errors.Is(err, ErrMissingServiceName) {
		t.Fatalf("create: err = %v, want ErrMissingServiceName", err)
	}
	_, err = UpdateServiceRaw(ctx, testServiceID, true, &ServiceUpdateRequestBody{ID: testServiceID}, adp, logger)
	if !errors.Is(err, ErrMissingServiceName) {
		t.Fatalf("update: err = %v, want ErrMissingServiceName", err)
	}
	if n := calls.Load(); n != 0 {
		t.Fatalf("sent %d request(s), want 0", n)
	}
}

func TestServiceRequestsSendName(t *testing.T) {
	adp, reqs, _ := serviceServer(t, http.StatusOK, `{}`)
	ctx, logger := context.Background(), log.NewNop()

	if _, err := CreateServiceRaw(ctx, &ServiceCreateRequestBody{ID: testServiceID, Name: "my-service"}, adp, logger); err != nil {
		t.Fatal(err)
	}
	if _, err := UpdateServiceRaw(ctx, testServiceID, true, &ServiceUpdateRequestBody{ID: testServiceID, Name: "my-service"}, adp, logger); err != nil {
		t.Fatal(err)
	}
	want := []serviceRequest{
		{method: "POST", path: "/1/services2"},
		{method: "PUT", path: "/1/services2/" + testServiceID, query: "force-create=true"},
	}
	if len(*reqs) != len(want) {
		t.Fatalf("got %d requests, want %d", len(*reqs), len(want))
	}
	for i, w := range want {
		g := (*reqs)[i]
		if g.method != w.method || g.path != w.path || g.query != w.query {
			t.Errorf("request %d = %s %s?%s, want %s %s?%s", i, g.method, g.path, g.query, w.method, w.path, w.query)
		}
		if g.body["name"] != "my-service" {
			t.Errorf("request %d: name = %v, want my-service", i, g.body["name"])
		}
	}
}

// Other commands find a 403 as an ApiError, and a 403 must not be retried.
func TestServiceUpdateForbidden(t *testing.T) {
	adp, _, calls := serviceServer(t, http.StatusForbidden, `{"message":"not allowed to update service"}`)

	_, err := UpdateServiceRaw(context.Background(), testServiceID, false,
		&ServiceUpdateRequestBody{ID: testServiceID, Name: "my-service"}, adp, log.NewNop())
	var apiErr *adapter.ApiError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusForbidden {
		t.Fatalf("err = %v, want ApiError with status 403", err)
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("sent %d request(s), want 1 (no retry)", n)
	}
}
