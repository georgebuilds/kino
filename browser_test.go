//go:build server

package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestBrowserForms(t *testing.T) {
	binary := os.Getenv("KINO_BROWSER_BINARY")
	if binary == "" {
		t.Skip("requires the loopback browser-test build")
	}
	browserEnv := os.Environ()
	isolateProfileConfig(t)
	ledger := NewApp()
	if _, err := ledger.openPath(filepath.Join(t.TempDir(), "Browser # fixture.kino"), true); err != nil {
		t.Fatal(err)
	}
	insertTestAccount(t, ledger, "Existing browser account")
	if err := ledger.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), binary)
	cmd.Env = append(os.Environ(), "WAILS_SERVER_HOST=127.0.0.1", fmt.Sprintf("WAILS_SERVER_PORT=%d", port))
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	client := &http.Client{Timeout: time.Second}
	deadline := time.Now().Add(10 * time.Second)
	for {
		response, err := client.Get(baseURL + "/health")
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("browser-test build did not start")
		}
		time.Sleep(50 * time.Millisecond)
	}

	browser := exec.CommandContext(t.Context(), "node", "frontend/tests/browser.mjs", baseURL)
	// Playwright uses the original environment to find its installed Chromium.
	browser.Env = browserEnv
	if output, err := browser.CombinedOutput(); err != nil {
		t.Fatalf("browser forms: %v\n%s", err, output)
	}
}
