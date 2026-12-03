package consultant_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/consul/api"
	"github.com/myENA/consultant/v2"
)

func newHTTPTestClient(t *testing.T, handler http.HandlerFunc) *consultant.Client {
	t.Helper()
	t.Setenv(api.HTTPTokenFileEnvName, "")
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client, err := consultant.NewClient(&api.Config{
		Address:    server.URL,
		Scheme:     "http",
		Token:      "test-token",
		HttpClient: server.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestClient_EnsureKeyHelpers(t *testing.T) {
	const payload = `{"enabled":true}`
	client := newHTTPTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		key, ok := strings.CutPrefix(r.URL.Path, "/v1/kv/config/")
		if !ok || r.Method != http.MethodGet || r.URL.Query().Get("dc") != "test-dc" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}

		var value string
		switch key {
		case "json":
			value = payload
		case "empty":
		case "invalid":
			value = "{"
		case "missing":
			http.NotFound(w, r)
			return
		case "unavailable":
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		default:
			t.Errorf("unexpected KV key: %q", key)
			http.NotFound(w, r)
			return
		}

		w.Header().Set("X-Consul-Index", "42")
		if err := json.NewEncoder(w).Encode([]api.KVPair{{Key: "config/" + key, Value: []byte(value)}}); err != nil {
			t.Errorf("encode KV response: %v", err)
		}
	})
	opts := &api.QueryOptions{Datacenter: "test-dc"}

	t.Run("string", func(t *testing.T) {
		for _, tc := range []struct {
			key, want string
		}{
			{key: "json", want: payload},
			{key: "empty", want: ""},
		} {
			t.Run(tc.key, func(t *testing.T) {
				got, meta, err := client.EnsureKeyString("config/"+tc.key, opts)
				if err != nil || got != tc.want || meta == nil || meta.LastIndex != 42 {
					t.Fatalf("EnsureKeyString() = %q, %+v, %v; want %q and index 42", got, meta, err, tc.want)
				}
			})
		}
	})

	t.Run("json", func(t *testing.T) {
		var cfg struct{ Enabled bool }
		meta, err := client.EnsureKeyJSON("config/json", opts, &cfg)
		if err != nil || !cfg.Enabled || meta == nil || meta.LastIndex != 42 {
			t.Fatalf("EnsureKeyJSON() decoded %+v, meta %+v, error %v; want Enabled=true and index 42", cfg, meta, err)
		}
	})

	t.Run("invalid-json", func(t *testing.T) {
		var cfg map[string]bool
		meta, err := client.EnsureKeyJSON("config/invalid", opts, &cfg)
		var syntaxErr *json.SyntaxError
		if meta != nil || !errors.As(err, &syntaxErr) {
			t.Fatalf("EnsureKeyJSON() = %+v, %v; want nil metadata and a JSON syntax error", meta, err)
		}
	})

	t.Run("missing-key", func(t *testing.T) {
		got, meta, err := client.EnsureKeyString("config/missing", opts)
		if got != "" || meta != nil || err == nil || err.Error() != "key not found" {
			t.Fatalf("EnsureKeyString() = %q, %+v, %v; want empty value, nil metadata, and key not found error", got, meta, err)
		}
	})

	t.Run("api-error", func(t *testing.T) {
		var cfg map[string]bool
		meta, err := client.EnsureKeyJSON("config/unavailable", opts, &cfg)
		var statusErr api.StatusError
		if meta != nil || !errors.As(err, &statusErr) || statusErr.Code != http.StatusServiceUnavailable {
			t.Fatalf("EnsureKeyJSON() = %+v, %v; want nil metadata and a 503 error", meta, err)
		}
	})
}

func TestClient_EnsureService(t *testing.T) {
	for _, tc := range []struct {
		name        string
		tag         string
		passingOnly bool
		body        string
		status      int
		wantAddress string
	}{
		{
			name:        "tagged with node address fallback",
			tag:         "primary",
			passingOnly: true,
			body:        `[{"Node":{"Address":"192.0.2.10"},"Service":{"ID":"web-1"}}]`,
			wantAddress: "192.0.2.10",
		},
		{
			name:        "untagged with explicit service address",
			body:        `[{"Node":{"Address":"192.0.2.10"},"Service":{"ID":"web-1","Address":"192.0.2.20"}}]`,
			wantAddress: "192.0.2.20",
		},
		{name: "missing service", tag: "missing", body: `[]`},
		{name: "api error", status: http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := newHTTPTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/v1/health/service/web" {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
				}
				var wantTags []string
				if tc.tag != "" {
					wantTags = []string{tc.tag}
				}
				var wantPassing []string
				if tc.passingOnly {
					wantPassing = []string{"1"}
				}
				query := r.URL.Query()
				if !slices.Equal(query["tag"], wantTags) || !slices.Equal(query["passing"], wantPassing) {
					t.Errorf("tag = %v, passing = %v; want %v and %v", query["tag"], query["passing"], wantTags, wantPassing)
				}
				if tc.status != 0 {
					http.Error(w, http.StatusText(tc.status), tc.status)
					return
				}
				w.Header().Set("X-Consul-Index", "42")
				_, _ = w.Write([]byte(tc.body))
			})

			svc, meta, err := client.EnsureService("web", tc.tag, tc.passingOnly, nil)
			if tc.status != 0 {
				var statusErr api.StatusError
				if svc != nil || meta != nil || !errors.As(err, &statusErr) || statusErr.Code != tc.status {
					t.Fatalf("EnsureService() = %+v, %+v, %v; want nil service and metadata and a %d error", svc, meta, err, tc.status)
				}
				return
			}
			if meta == nil || meta.LastIndex != 42 {
				t.Fatalf("EnsureService() metadata = %+v; want index 42", meta)
			}
			if tc.wantAddress == "" {
				if svc != nil || err == nil || !strings.Contains(err.Error(), "not found") {
					t.Fatalf("EnsureService() = %+v, %v; want nil service and not found error", svc, err)
				}
				return
			}
			if err != nil || svc == nil || svc.Service == nil || svc.Service.ID != "web-1" || svc.Service.Address != tc.wantAddress {
				t.Fatalf("EnsureService() = %+v, %v; want web-1 at %s", svc, err, tc.wantAddress)
			}
		})
	}
}
