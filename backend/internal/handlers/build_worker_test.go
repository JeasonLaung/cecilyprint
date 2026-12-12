package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWorkerBuildProtocol(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		stream    string
		wantError string
	}{
		{"complete", 200, "{\"log\":\"generating HTML\"}\n{\"done\":true}\n", ""},
		{"failed", 200, "{\"log\":\"generating HTML\"}\n{\"done\":true,\"error\":\"Astro failed\"}\n", "Astro failed"},
		{"interrupted", 200, "{\"log\":\"generating HTML\"}\n", "before completion"},
		{"busy", 409, "another build is running", "409"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var input map[string]string
				if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
					t.Error(err)
				}
				if r.Method != "POST" || r.URL.Path != "/build" || input["version"] != "20261015010101" || input["target"] != TargetFront {
					t.Errorf("unexpected request: %s %s %v", r.Method, r.URL.Path, input)
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.stream)
			}))
			defer server.Close()
			transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
			}}
			defer transport.CloseIdleConnections()
			var lines []string
			err := workerBuildRequest(context.Background(), &http.Client{Transport: transport}, "20261015010101", TargetFront, func(line string) { lines = append(lines, line) })
			if tc.wantError == "" && err != nil {
				t.Fatal(err)
			}
			if tc.wantError != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError)) {
				t.Fatalf("expected %q, got %v", tc.wantError, err)
			}
			if tc.status == 200 && strings.Join(lines, "") != "generating HTML" {
				t.Fatalf("logs lost: %v", lines)
			}
		})
	}
}

func TestWorkerBuildCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := workerBuild(ctx, "unused.sock", "20261015010101", TargetFront, func(string) {}); err == nil {
		t.Fatal("cancelled task succeeded")
	}
}
