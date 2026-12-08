package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type pingFunc func(context.Context) error

func (ping pingFunc) Ping(ctx context.Context) error {
	return ping(ctx)
}

func TestLivenessDoesNotDependOnDatabase(t *testing.T) {
	router := newTestHandler(t, func(context.Context) error {
		t.Fatal("liveness must not contact PostgreSQL")
		return nil
	}, time.Second)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"status":"ok"`) {
		t.Fatalf("unexpected liveness response: %d %s", response.Code, response.Body.String())
	}
}

func TestReadinessHidesDatabaseError(t *testing.T) {
	router := newTestHandler(t, func(context.Context) error {
		return errors.New("private PostgreSQL connection detail")
	}, time.Second)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	problem := decodeError(t, response)
	if response.Code != http.StatusServiceUnavailable || problem.Code != "DATABASE_UNAVAILABLE" {
		t.Fatalf("unexpected readiness response: %d %+v", response.Code, problem)
	}
	if strings.Contains(response.Body.String(), "private") {
		t.Fatal("database detail leaked into the public response")
	}
}

func TestReadinessIsBoundedAndRespectsCancellation(t *testing.T) {
	tests := []struct {
		name     string
		cancel   bool
		expected error
	}{
		{"timeout", false, context.DeadlineExceeded},
		{"cancelled request", true, context.Canceled},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var pingError error
			router := newTestHandler(t, func(ctx context.Context) error {
				<-ctx.Done()
				pingError = ctx.Err()
				return pingError
			}, 25*time.Millisecond)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if test.cancel {
				cancel()
			}
			request := httptest.NewRequest(http.MethodGet, "/readyz", nil).WithContext(ctx)
			response := httptest.NewRecorder()
			startedAt := time.Now()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusServiceUnavailable || !errors.Is(pingError, test.expected) {
				t.Fatalf("unexpected result: status %d, ping error %v", response.Code, pingError)
			}
			if time.Since(startedAt) > time.Second {
				t.Fatal("readiness ignored its deadline")
			}
		})
	}
}

func TestUnknownRouteAndWrongMethodReturnJSON(t *testing.T) {
	router := newTestHandler(t, func(context.Context) error { return nil }, time.Second)
	tests := []struct {
		method string
		path   string
		status int
		code   string
	}{
		{http.MethodGet, "/unknown", http.StatusNotFound, "NOT_FOUND"},
		{http.MethodPost, "/readyz", http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED"},
	}
	for _, test := range tests {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(test.method, test.path, nil))
		problem := decodeError(t, response)
		if response.Code != test.status || problem.Code != test.code {
			t.Fatalf("unexpected result for %s %s: %d %+v", test.method, test.path, response.Code, problem)
		}
		if problem.RequestID == "" || problem.RequestID != response.Header().Get("X-Request-ID") {
			t.Fatal("error and response header must have the same request ID")
		}
		if test.status == http.StatusMethodNotAllowed && response.Header().Get("Allow") != "GET, HEAD" {
			t.Fatal("missing allowed methods")
		}
	}
}

func TestRequestLogOmitsQueryAndCookies(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	router, err := NewHandler(logger, pingFunc(func(context.Context) error { return nil }), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/healthz?token=do-not-log-this", nil)
	request.Header.Set("Cookie", "session=do-not-log-this")
	request.Header.Set("X-Request-ID", "untrusted-client-id")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if strings.Contains(logs.String(), "do-not-log-this") {
		t.Fatal("query or cookie leaked into the request log")
	}
	id := response.Header().Get("X-Request-ID")
	if id == "" || id == "untrusted-client-id" || !strings.Contains(logs.String(), id) {
		t.Fatal("server must generate and log its own request ID")
	}
}

func TestRecoveryReturnsJSONAndServerKeepsWorking(t *testing.T) {
	router := newTestHandler(t, func(context.Context) error {
		panic("private panic detail")
	}, time.Second)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if response.Code != http.StatusInternalServerError || decodeError(t, response).Code != "INTERNAL_ERROR" {
		t.Fatal("panic did not produce a structured error")
	}
	if strings.Contains(response.Body.String(), "private") {
		t.Fatal("panic detail leaked into the public response")
	}
	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if response.Code != http.StatusOK {
		t.Fatal("server did not recover for the next request")
	}
}

func TestRecoveryAbortsAlreadyStartedResponse(t *testing.T) {
	h := &handler{logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	router := h.observeRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		panic("response already started")
	}))
	defer func() {
		if recovered := recover(); recovered != http.ErrAbortHandler {
			t.Fatalf("expected connection abort, got %v", recovered)
		}
	}()
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
}

func TestEmbeddedOpenAPIAndHead(t *testing.T) {
	router := newTestHandler(t, func(context.Context) error { return nil }, time.Second)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(method, "/openapi.yaml", nil))
		if response.Code != http.StatusOK || !strings.HasPrefix(response.Header().Get("Content-Type"), "application/yaml") {
			t.Fatalf("OpenAPI unavailable for %s: %d", method, response.Code)
		}
		if method == http.MethodGet && !strings.HasPrefix(response.Body.String(), "openapi: 3.0.3") {
			t.Fatal("embedded document is missing")
		}
		if method == http.MethodHead && response.Body.Len() != 0 {
			t.Fatal("HEAD must not return a body")
		}
	}
}

func newTestHandler(t *testing.T, ping pingFunc, timeout time.Duration) http.Handler {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router, err := NewHandler(logger, ping, timeout)
	if err != nil {
		t.Fatal(err)
	}
	return router
}

func decodeError(t *testing.T, response *httptest.ResponseRecorder) errorResponse {
	t.Helper()
	if !strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") {
		t.Fatal("error response is not JSON")
	}
	var problem errorResponse
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	return problem
}
