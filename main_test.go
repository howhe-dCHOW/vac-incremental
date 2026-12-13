package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPingEndpointSendsJSONRPC(t *testing.T) {
	var got rpcRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":"ok"}`))
	}))
	defer server.Close()

	if err := pingEndpoint(context.Background(), server.Client(), server.URL); err != nil {
		t.Fatalf("pingEndpoint: %v", err)
	}
	if got.Method != "web3_clientVersion" {
		t.Fatalf("method = %q", got.Method)
	}
	if got.JSONRPC != "2.0" || got.ID != 1 {
		t.Fatalf("unexpected envelope: %+v", got)
	}
}

func TestPingEndpointRejectsNonHTTPScheme(t *testing.T) {
	if err := pingEndpoint(context.Background(), http.DefaultClient, "ftp://rpc.local"); err == nil {
		t.Fatal("expected scheme error")
	}
}

func TestPingEndpointReportsBadStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	err := pingEndpoint(context.Background(), server.Client(), server.URL)
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("err = %v, want 503", err)
	}
}

func TestRunRejectsMissingArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(nil, &stdout, &stderr); code != 2 {
		t.Fatalf("code = %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "usage: vac") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}
