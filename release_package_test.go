package main

import (
	"debug/buildinfo"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	selfupdate "github.com/creativeprojects/go-selfupdate"
)

// TestReleasePackageUpgrade runs on each native packaging runner against the
// archive produced by the same workflow that stages public releases.
func TestReleasePackageUpgrade(t *testing.T) {
	dir := os.Getenv("KINO_PACKAGE_DIR")
	if dir == "" {
		t.Skip("requires a native Kino release archive")
	}
	pilotVersion := os.Getenv("KINO_PACKAGE_VERSION")
	suffix := ".zip"
	executable := "kino"
	switch runtime.GOOS {
	case "linux":
		suffix = ".tar.gz"
	case "windows":
		executable += ".exe"
	}
	assetName := fmt.Sprintf("kino-v%s-%s-%s%s", pilotVersion, runtime.GOOS, runtime.GOARCH, suffix)
	archive := filepath.Join(dir, assetName)
	checksum, err := os.ReadFile(archive + ".sha256")
	if err != nil {
		t.Fatal(err)
	}
	var server *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/"+repoSlug+"/manifest.yaml", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `releases:
  - id: 1
    tag_name: v%s
    assets:
      - id: 2
        name: %s
        url: %s/%s
      - id: 3
        name: %s.sha256
        url: %s/%s.sha256
`, pilotVersion, assetName, server.URL, assetName, assetName, server.URL, assetName)
	})
	mux.HandleFunc("/"+assetName, func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, archive)
	})
	mux.HandleFunc("/"+assetName+".sha256", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(checksum)
	})
	mux.HandleFunc("/bad.sha256", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "%s  %s\n", strings.Repeat("0", 64), assetName)
	})
	server = httptest.NewServer(mux)
	defer server.Close()
	source, err := selfupdate.NewHttpSource(selfupdate.HttpConfig{BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	updater, err := selfupdate.NewUpdater(selfupdate.Config{Source: source, Validator: &selfupdate.SHAValidator{}})
	if err != nil {
		t.Fatal(err)
	}
	release, found, err := updater.DetectLatest(t.Context(), selfupdate.ParseSlug(repoSlug))
	if err != nil || !found || release.AssetName != assetName || release.ValidationAssetURL != server.URL+"/"+assetName+".sha256" {
		t.Fatalf("release detection = %+v, found = %t, err = %v", release, found, err)
	}
	if release.LessOrEqual("0.2.8") {
		t.Fatal("the packaged version does not offer an upgrade to v0.2.8 clients")
	}

	target := filepath.Join(t.TempDir(), executable)
	install := func(release *selfupdate.Release) error {
		return updater.UpdateTo(t.Context(), release, target)
	}
	if runtime.GOOS == "darwin" {
		bundle := filepath.Join(filepath.Dir(target), "kino.app")
		target = filepath.Join(bundle, "Contents", "MacOS", executable)
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			t.Fatal(err)
		}
		install = func(release *selfupdate.Release) error {
			return installMacOSUpdate(t.Context(), release, bundle, nil)
		}
	}
	const old = "disposable v0.2.8 install"
	if err := os.WriteFile(target, []byte(old), 0700); err != nil {
		t.Fatal(err)
	}
	bad := *release
	bad.ValidationAssetURL = server.URL + "/bad.sha256"
	if err := install(&bad); err == nil || !strings.Contains(err.Error(), "validat") && !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("bad checksum error = %v", err)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != old {
		t.Fatalf("bad update modified the existing install: %v", err)
	}
	if err := install(release); err != nil {
		t.Fatal(err)
	}
	info, err := buildinfo.ReadFile(target)
	if err != nil || info.Path != "kino" || !strings.HasPrefix(info.GoVersion, "go1.26.") {
		t.Fatalf("installed executable build info = %v, err = %v", info, err)
	}
	for _, dependency := range info.Deps {
		if dependency.Path == wailsModulePath && dependency.Version == "v3.2.0" {
			return
		}
	}
	t.Fatal("installed executable does not contain the pinned Wails runtime")
}
