package provider

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/tuzzmaniandevil/porkbun-go"
)

func TestGetPorkbunClient_unexpectedType(t *testing.T) {
	var diags diag.Diagnostics

	if client := getPorkbunClient("not a client", &diags); client != nil {
		t.Fatalf("expected nil client, got %v", client)
	}
	if !diags.HasError() {
		t.Fatal("expected an error diagnostic for unexpected provider data")
	}
}

func TestGetPorkbunClient_nil(t *testing.T) {
	var diags diag.Diagnostics

	if client := getPorkbunClient(nil, &diags); client != nil {
		t.Fatalf("expected nil client, got %v", client)
	}
	if diags.HasError() {
		t.Fatalf("expected no diagnostics, got %v", diags)
	}
}

func TestIsReadOnlyRequest(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{"/api/json/v3/ping", true},
		{"/api/json/v3/dns/retrieve/example.com", true},
		{"/api/json/v3/dns/retrieve/example.com/123", true},
		{"/api/json/v3/dns/getDnssecRecords/example.com", true},
		{"/api/json/v3/domain/getNs/example.com", true},
		{"/api/json/v3/domain/listAll", true},
		{"/api/json/v3/domain/getUrlForwarding/example.com", true},
		{"/api/json/v3/ssl/retrieve/example.com", true},
		{"/api/json/v3/dns/create/example.com", false},
		{"/api/json/v3/dns/create/getexample.com", false},
		{"/api/json/v3/dns/edit/example.com/123", false},
		{"/api/json/v3/dns/delete/example.com/123", false},
		{"/api/json/v3/domain/addUrlForward/example.com", false},
		{"/api/json/v3/domain/updateNs/example.com", false},
		{"/unrelated", false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "https://api.porkbun.com"+tt.path, nil)
			if got := isReadOnlyRequest(req); got != tt.want {
				t.Errorf("isReadOnlyRequest(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

// recordKeys starts a server that fails the first request with a 500 and
// records the Idempotency-Key of every request it receives.
func recordKeys(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	var (
		mu   sync.Mutex
		keys []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		keys = append(keys, r.Header.Get(idempotencyKeyHeader))
		first := len(keys) == 1
		mu.Unlock()
		if first {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	return srv, &keys
}

func doPost(t *testing.T, url string) {
	t.Helper()
	client := newRetryableHTTPClient(3, time.Millisecond, time.Millisecond)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
}

func TestRetryableHTTPClient_writeRetriesReuseIdempotencyKey(t *testing.T) {
	srv, keys := recordKeys(t)
	doPost(t, srv.URL+"/api/json/v3/dns/create/example.com")

	if len(*keys) != 2 {
		t.Fatalf("expected one retry (2 requests), got %d", len(*keys))
	}
	if (*keys)[0] == "" {
		t.Fatal("expected the write request to carry an Idempotency-Key")
	}
	if (*keys)[0] != (*keys)[1] {
		t.Fatalf("expected the retry to reuse the key, got %q then %q", (*keys)[0], (*keys)[1])
	}
}

func TestRetryableHTTPClient_readHasNoIdempotencyKey(t *testing.T) {
	srv, keys := recordKeys(t)
	doPost(t, srv.URL+"/api/json/v3/dns/retrieve/example.com")

	for i, k := range *keys {
		if k != "" {
			t.Fatalf("request %d: expected no Idempotency-Key on a read, got %q", i, k)
		}
	}
}

func TestRetryableHTTPClient_retriesIdempotencyKeyInUse(t *testing.T) {
	var (
		mu   sync.Mutex
		hits int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits++
		first := hits == 1
		mu.Unlock()
		if first {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"status":"ERROR","code":"IDEMPOTENCY_KEY_IN_USE","message":"in flight"}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":"SUCCESS"}`))
	}))
	defer srv.Close()

	doPost(t, srv.URL+"/api/json/v3/dns/create/example.com")

	if hits != 2 {
		t.Fatalf("expected the in-flight conflict to be retried once (2 requests), got %d", hits)
	}
}

func TestRetryableHTTPClient_otherConflictIsNotRetried(t *testing.T) {
	const body = `{"status":"ERROR","code":"RECORD_CONFLICT","message":"not IDEMPOTENCY_KEY_IN_USE"}`
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	client := newRetryableHTTPClient(3, time.Millisecond, time.Millisecond)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/api/json/v3/dns/create/example.com", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()

	got, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if hits != 1 {
		t.Fatalf("expected an unrelated conflict to be sent once, got %d requests", hits)
	}
	if string(got) != body {
		t.Fatalf("expected the response body to be preserved, got %q", got)
	}
}

func TestRetryableHTTPClient_distinctKeysPerWrite(t *testing.T) {
	var keys []string
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		keys = append(keys, r.Header.Get(idempotencyKeyHeader))
		mu.Unlock()
	}))
	defer srv.Close()

	doPost(t, srv.URL+"/api/json/v3/dns/create/example.com")
	doPost(t, srv.URL+"/api/json/v3/dns/create/example.com")

	if len(keys) != 2 || keys[0] == keys[1] {
		t.Fatalf("expected two distinct keys for two separate writes, got %q", keys)
	}
}

func TestRetryableHTTPClient_FinalAPIError(t *testing.T) {
	for _, tc := range []struct {
		status, retries int
		code            string
	}{
		{http.StatusTooManyRequests, 0, "RATE_LIMITED"},
		{http.StatusServiceUnavailable, 2, "UNAVAILABLE"},
		{http.StatusConflict, 1, "IDEMPOTENCY_KEY_IN_USE"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.WriteHeader(tc.status)
				_, _ = fmt.Fprintf(w, `{"status":"ERROR","code":%q,"message":"busy","next_action":{"hint":"Try later."}}`, tc.code)
			}))
			defer srv.Close()
			client := porkbun.NewClient(&porkbun.Options{
				BaseURL:    srv.URL,
				HTTPClient: newRetryableHTTPClient(tc.retries, time.Millisecond, time.Millisecond),
			})
			_, err := client.DNS.DeleteRecord(t.Context(), "example.com", 42)
			if err == nil {
				t.Fatal("expected API error")
			}
			if got, want := apiErrorDetail(err), "Code: "+tc.code+"\nMessage: busy\nSuggested action: Try later."; got != want {
				t.Errorf("got %q, want %q", got, want)
			}
			if got := int(calls.Load()); got != tc.retries+1 {
				t.Errorf("got %d requests, want %d", got, tc.retries+1)
			}
		})
	}
}

func TestRetryableHTTPClient_RejectRedirects(t *testing.T) {
	for _, tc := range []struct {
		method string
		status int
	}{
		{http.MethodGet, http.StatusFound},
		{http.MethodPost, http.StatusTemporaryRedirect},
		{http.MethodPost, http.StatusPermanentRedirect},
	} {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			target := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
				t.Error("followed API redirect")
			}))
			defer target.Close()

			var requests atomic.Int32
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				http.Redirect(w, r, target.URL, tc.status)
			}))
			defer api.Close()
			client := porkbun.NewClient(&porkbun.Options{
				BaseURL: api.URL, APIKey: "test-key", SecretAPIKey: "test-secret",
				HTTPClient: newRetryableHTTPClient(2, time.Millisecond, time.Millisecond),
			})
			var err error
			if tc.method == http.MethodGet {
				_, err = client.Domains.GetDomain(t.Context(), "example.com", nil)
			} else {
				_, err = client.DNS.DeleteRecord(t.Context(), "example.com", 42)
			}
			apiErr, ok := errors.AsType[*porkbun.ErrorResponse](err)
			if !ok || apiErr.HTTPResponse == nil || apiErr.HTTPResponse.StatusCode != tc.status {
				t.Fatalf("expected SDK error for HTTP %d, got %v", tc.status, err)
			}
			if got := requests.Load(); got != 1 {
				t.Fatalf("got %d requests to original API, want 1", got)
			}
		})
	}
}
