package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUnitObservability(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /items/{id}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") == "missing" {
			w.WriteHeader(404)
		} else {
			w.Write([]byte("ok"))
		}
	})
	var logs bytes.Buffer
	h := observe("test", mux, &logs)
	for _, path := range []string{"/items/one", "/items/missing"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", path, nil))
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	for _, want := range []string{`http_requests_total{method="GET",route="GET /items/{id}",service="test",status="200"} 1`, `status="404"} 1`, "http_request_duration_seconds_count"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Fatalf("missing metric %s", want)
		}
	}
	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("logs=%s", logs.String())
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(lines[1]), &entry); err != nil {
		t.Fatal(err)
	}
	if entry["level"] != "WARN" || entry["service"] != "test" || entry["status"] != float64(404) {
		t.Fatalf("log=%v", entry)
	}
}

func TestComponentAccounts(t *testing.T) {
	mux := http.NewServeMux()
	accounts(mux)
	server := httptest.NewServer(mux)
	defer server.Close()
	for _, tc := range []struct {
		path, body string
		status     int
	}{
		{"/users", `{"email":"component@example.test","name":"Test","password":"training123"}`, 201},
		{"/auth/login", `{"email":"component@example.test","password":"wrong"}`, 401},
		{"/auth/login", `{"email":"component@example.test","password":"training123"}`, 200},
	} {
		resp, err := http.Post(server.URL+tc.path, "application/json", strings.NewReader(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != tc.status {
			t.Fatalf("%s: %d != %d", tc.path, resp.StatusCode, tc.status)
		}
	}
}
func TestComponentCartsWithCatalogStub(t *testing.T) {
	stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/products/p-7" {
			t.Errorf("unexpected catalog path: %s", r.URL.Path)
		}
		write(w, 200, Product{ProductID: "p-7", Price: 1500, Stock: 12})
	}))
	defer stub.Close()
	t.Setenv("CATALOG_URL", stub.URL)
	mux := http.NewServeMux()
	carts(mux)
	server := httptest.NewServer(mux)
	defer server.Close()
	resp, err := http.Post(server.URL+"/carts/u-test/items", "application/json", strings.NewReader(`{"productId":"p-7","quantity":2}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var cart Cart
	if err := json.NewDecoder(resp.Body).Decode(&cart); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 || cart.Total != 3000 || len(cart.Items) != 1 {
		t.Fatalf("status=%d cart=%+v", resp.StatusCode, cart)
	}
	stub.Close()
	failed, err := http.Post(server.URL+"/carts/u-test/items", "application/json", strings.NewReader(`{"productId":"p-7","quantity":1}`))
	if err != nil {
		t.Fatal(err)
	}
	defer failed.Body.Close()
	if failed.StatusCode != 502 {
		t.Fatalf("unavailable catalog status=%d", failed.StatusCode)
	}
}
