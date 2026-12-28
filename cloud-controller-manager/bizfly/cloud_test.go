package bizfly

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bizflycloud/gobizfly"
)

func TestServiceKeySentToLoadBalancerOnly(t *testing.T) {
	const key = "test-key"
	mux := http.NewServeMux()
	ts := httptest.NewServer(mux)
	defer ts.Close()

	got := map[string]string{}
	record := func(name, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			got[name] = r.Header.Get("X-BKE-Service-Key")
			_, _ = w.Write([]byte(body))
		}
	}
	mux.HandleFunc("/api/loadbalancers/", record("lb", `{}`))
	mux.HandleFunc("/iaas-cloud/api/", record("server", `[]`))
	mux.HandleFunc("/api/loadbalancers/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	})
	mux.HandleFunc("/elsewhere", record("redirect", `{}`))

	client := newFakeBizflyClient(t, mux, ts.URL)
	httpClient := &http.Client{}
	if err := gobizfly.WithHTTPClient(httpClient)(client); err != nil {
		t.Fatal(err)
	}

	call := func() {
		t.Helper()
		if _, err := client.CloudLoadBalancer.Get(context.Background(), "lb-1"); err != nil {
			t.Fatalf("get load balancer: %v", err)
		}
		if _, err := client.CloudServer.List(context.Background(), &gobizfly.ServerListOptions{}); err != nil {
			t.Fatalf("list servers: %v", err)
		}
		resp, err := httpClient.Get(ts.URL + "/api/loadbalancers/redirect")
		if err != nil {
			t.Fatalf("redirect: %v", err)
		}
		resp.Body.Close()
	}

	for _, k := range []string{"", key} {
		if err := setServiceKey(httpClient, client, k); err != nil {
			t.Fatal(err)
		}
		call()
		if got["lb"] != k {
			t.Errorf("load balancer got key %q, want %q", got["lb"], k)
		}
		for _, other := range []string{"server", "redirect"} {
			if v, called := got[other]; !called || v != "" {
				t.Errorf("%s: called=%v, key=%q, want called without key", other, called, v)
			}
		}
	}
}

func TestServiceKeyRefusedWithoutCatalogEntry(t *testing.T) {
	client, err := gobizfly.NewClient()
	if err != nil {
		t.Fatal(err)
	}
	httpClient := &http.Client{}
	if err := setServiceKey(httpClient, client, "test-key"); err == nil || httpClient.Transport != nil {
		t.Fatalf("expected an error and no transport, got err=%v transport=%v", err, httpClient.Transport)
	}
}
