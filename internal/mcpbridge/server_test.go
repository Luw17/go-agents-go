package mcpbridge

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"go-agents-go/internal/remote"
	"go-agents-go/internal/store"
)

func TestMCPServerInitializeAndToolsList(t *testing.T) {
	cli := remote.NewClient(store.SSHConfig{
		Host:       "dev-staging",
		BasePath:   "/var/www/site",
		WritePaths: []string{"wp-content/plugins/meu-plugin"},
		AllowExec:  false,
	}, "")

	srv, err := Start(cli)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	// Unauthorized request must be rejected.
	resp, err := http.Post(srv.URL(), "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	if err != nil {
		t.Fatalf("POST unauth: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", resp.StatusCode)
	}

	// WriteTempConfig must create a valid 0600 JSON file with Bearer header.
	cfgPath, cleanup, err := srv.WriteTempConfig()
	if err != nil {
		t.Fatalf("WriteTempConfig: %v", err)
	}
	defer cleanup()

	rawCfg, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read temp config: %v", err)
	}
	if !strings.Contains(string(rawCfg), srv.URL()) {
		t.Fatalf("temp config missing server URL: %s", string(rawCfg))
	}

	// Authorized tools/list call.
	body := `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
	req, _ := http.NewRequest(http.MethodPost, srv.URL(), bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+srv.token)

	resp2, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST tools/list: %v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp2.StatusCode)
	}

	var rpc struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp2.Body).Decode(&rpc); err != nil {
		t.Fatalf("decode tools/list: %v", err)
	}
	if len(rpc.Result.Tools) != 7 {
		t.Fatalf("expected 7 remote tools, got %d", len(rpc.Result.Tools))
	}

	// Calling remote_exec when AllowExec == false must return isError=true cleanly.
	execBody := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"remote_exec","arguments":{"command":"ls"}}}`
	req3, _ := http.NewRequest(http.MethodPost, srv.URL(), bytes.NewBufferString(execBody))
	req3.Header.Set("Content-Type", "application/json")
	req3.Header.Set("Authorization", "Bearer "+srv.token)
	resp3, err := http.DefaultClient.Do(req3)
	if err != nil {
		t.Fatalf("POST remote_exec: %v", err)
	}
	defer resp3.Body.Close()
	var callResp struct {
		Result struct {
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp3.Body).Decode(&callResp); err != nil {
		t.Fatalf("decode remote_exec: %v", err)
	}
	if !callResp.Result.IsError {
		t.Fatalf("expected isError=true when AllowExec is false")
	}
}
