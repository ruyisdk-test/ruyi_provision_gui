package provision

import (
	"archive/tar"
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
)

func TestSnapshotURL(t *testing.T) {
	date := time.Date(2026, 7, 7, 0, 0, 0, 0, time.UTC)
	want := "https://gitee.com/ruyisdk/packages-index/releases/download/20260707/images.tar.zstd"
	for _, input := range []string{
		"https://gitee.com/ruyisdk/packages-index/releases/",
		"https://gitee.com/ruyisdk/packages-index/releases/download/20260707/images.tar.zstd",
	} {
		if got := SnapshotURL(input, date); got != want {
			t.Fatalf("SnapshotURL(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestExtractTarZstdAndFindSnapshotRoot(t *testing.T) {
	root := t.TempDir()
	snapshotPath := filepath.Join(root, "images.tar.zstd")
	if err := writeTestSnapshot(snapshotPath); err != nil {
		t.Fatalf("writeTestSnapshot() error = %v", err)
	}

	extractDir := filepath.Join(root, "extract")
	if err := os.MkdirAll(extractDir, 0755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := extractTarZstd(snapshotPath, extractDir); err != nil {
		t.Fatalf("extractTarZstd() error = %v", err)
	}
	found, err := findSnapshotRoot(extractDir)
	if err != nil {
		t.Fatalf("findSnapshotRoot() error = %v", err)
	}
	if filepath.Base(found) != "packages-index" {
		t.Fatalf("findSnapshotRoot() = %q, want packages-index directory", found)
	}
}

func TestDownloadLatestSnapshotFallsBackPast404(t *testing.T) {
	root := t.TempDir()
	snapshotPath := filepath.Join(root, "images.tar.zstd")
	if err := writeTestSnapshot(snapshotPath); err != nil {
		t.Fatalf("writeTestSnapshot() error = %v", err)
	}
	snapshotData, err := os.ReadFile(snapshotPath)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}

	now := time.Date(2026, 7, 10, 12, 0, 0, 0, snapshotDateLocation)
	today := snapshotStartDate(now)
	yesterday := today.AddDate(0, 0, -1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/download/" + today.Format("20060102") + "/images.tar.zstd":
			http.NotFound(w, r)
		case "/releases/download/" + yesterday.Format("20060102") + "/images.tar.zstd":
			if r.Method == http.MethodHead {
				return
			}
			_, _ = w.Write(snapshotData)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	dest := filepath.Join(root, "downloaded.tar.zstd")
	date, err := downloadLatestSnapshotFromDate(server.URL+"/releases", dest, nil, now)
	if err != nil {
		t.Fatalf("downloadLatestSnapshot() error = %v", err)
	}
	if got, want := date.Format("20060102"), yesterday.Format("20060102"); got != want {
		t.Fatalf("downloadLatestSnapshot() date = %s, want %s", got, want)
	}
	if info, err := os.Stat(dest); err != nil || info.Size() == 0 {
		t.Fatalf("downloaded snapshot stat = %v, %v", info, err)
	}
}

func TestLatestAvailableSnapshotRecordsAndSkipsCurrent404(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "packages-index")
	now := time.Date(2026, 7, 10, 12, 0, 0, 0, snapshotDateLocation)
	today := snapshotStartDate(now)
	yesterday := today.AddDate(0, 0, -1)
	todayPath := "/releases/download/" + today.Format("20060102") + "/images.tar.zstd"
	todayRequests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case todayPath:
			todayRequests++
			http.NotFound(w, r)
		case "/releases/download/" + yesterday.Format("20060102") + "/images.tar.zstd":
			return
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	state := snapshotState{}
	candidate, err := latestAvailableSnapshot(server.URL+"/releases", today, now, repoDir, &state, nil)
	if err != nil {
		t.Fatalf("latestAvailableSnapshot() error = %v", err)
	}
	if got, want := candidate.DateString, yesterday.Format("20060102"); got != want {
		t.Fatalf("latestAvailableSnapshot() = %s, want %s", got, want)
	}
	if todayRequests != 1 {
		t.Fatalf("today snapshot requests = %d, want 1", todayRequests)
	}
	loaded := loadSnapshotState(repoDir)
	if loaded.NotFound[today.Format("20060102")] == "" {
		t.Fatalf("missing snapshot was not persisted in state")
	}

	state = loaded
	_, err = latestAvailableSnapshot(server.URL+"/releases", today, now.Add(10*time.Minute), repoDir, &state, nil)
	if err != nil {
		t.Fatalf("latestAvailableSnapshot() second call error = %v", err)
	}
	if todayRequests != 1 {
		t.Fatalf("today snapshot was rechecked within TTL; requests = %d, want 1", todayRequests)
	}
}

func TestLatestAvailableSnapshotRechecksCurrent404AfterTTL(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "packages-index")
	now := time.Date(2026, 7, 10, 12, 0, 0, 0, snapshotDateLocation)
	today := snapshotStartDate(now)
	todayString := today.Format("20060102")
	todayRequests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/releases/download/"+todayString+"/images.tar.zstd" {
			todayRequests++
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	state := snapshotState{NotFound: map[string]string{
		todayString: now.Add(-2 * snapshotNotFoundCurrentDayTTL).Format(time.RFC3339),
	}}
	candidate, err := latestAvailableSnapshot(server.URL+"/releases", today, now, repoDir, &state, nil)
	if err != nil {
		t.Fatalf("latestAvailableSnapshot() error = %v", err)
	}
	if candidate.DateString != todayString {
		t.Fatalf("latestAvailableSnapshot() = %s, want %s", candidate.DateString, todayString)
	}
	if todayRequests != 1 {
		t.Fatalf("today snapshot requests = %d, want 1", todayRequests)
	}
}

func TestLatestAvailableSnapshotSkipsPast404CheckedAfterDatePassed(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "packages-index")
	now := time.Date(2026, 7, 10, 12, 0, 0, 0, snapshotDateLocation)
	yesterday := snapshotStartDate(now).AddDate(0, 0, -1)
	older := yesterday.AddDate(0, 0, -1)
	yesterdayString := yesterday.Format("20060102")
	yesterdayRequests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/download/" + yesterdayString + "/images.tar.zstd":
			yesterdayRequests++
			http.NotFound(w, r)
		case "/releases/download/" + older.Format("20060102") + "/images.tar.zstd":
			return
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	state := snapshotState{NotFound: map[string]string{
		yesterdayString: now.Format(time.RFC3339),
	}}
	candidate, err := latestAvailableSnapshot(server.URL+"/releases", yesterday, now, repoDir, &state, nil)
	if err != nil {
		t.Fatalf("latestAvailableSnapshot() error = %v", err)
	}
	if got, want := candidate.DateString, older.Format("20060102"); got != want {
		t.Fatalf("latestAvailableSnapshot() = %s, want %s", got, want)
	}
	if yesterdayRequests != 0 {
		t.Fatalf("past 404 snapshot was rechecked; requests = %d, want 0", yesterdayRequests)
	}
}

func TestEnsureRepoReusesCachedTarballAndRecordsVersion(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "packages-index")
	now := time.Date(2026, 7, 10, 12, 0, 0, 0, snapshotDateLocation)
	dateString := snapshotStartDate(now).Format("20060102")
	if err := os.MkdirAll(snapshotTarballDir(repoDir), 0755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := writeTestSnapshot(snapshotTarballPath(repoDir, dateString)); err != nil {
		t.Fatalf("writeTestSnapshot() error = %v", err)
	}
	getRequests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/releases/download/"+dateString+"/images.tar.zstd" {
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodGet {
			getRequests++
			http.Error(w, "cached tarball should be used", http.StatusInternalServerError)
		}
	}))
	defer server.Close()

	if err := ensureRepoWithProgressAt(repoDir, server.URL+"/releases", nil, now); err != nil {
		t.Fatalf("EnsureRepoWithProgress() error = %v", err)
	}
	if !repoLooksReady(repoDir) {
		t.Fatalf("repository was not installed from cached tarball")
	}
	if getRequests != 0 {
		t.Fatalf("snapshot was downloaded despite cache; GET requests = %d", getRequests)
	}
	state := loadSnapshotState(repoDir)
	if state.ExtractedDate != dateString || state.CachedTarballDate != dateString {
		t.Fatalf("snapshot state = extracted %q cached %q, want %s", state.ExtractedDate, state.CachedTarballDate, dateString)
	}
}

func TestEnsureSnapshotTarballDeletesOlderTarball(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "packages-index")
	newDate := "20260710"
	oldDate := "20260709"
	if err := os.MkdirAll(snapshotTarballDir(repoDir), 0755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	oldPath := snapshotTarballPath(repoDir, oldDate)
	if err := os.WriteFile(oldPath, []byte("old"), 0644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	snapshotPath := filepath.Join(root, "images.tar.zstd")
	if err := writeTestSnapshot(snapshotPath); err != nil {
		t.Fatalf("writeTestSnapshot() error = %v", err)
	}
	snapshotData, err := os.ReadFile(snapshotPath)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(snapshotData)
	}))
	defer server.Close()

	state := snapshotState{}
	path, err := ensureSnapshotTarball(repoDir, snapshotCandidate{DateString: newDate, URL: server.URL}, &state, nil)
	if err != nil {
		t.Fatalf("ensureSnapshotTarball() error = %v", err)
	}
	if path != snapshotTarballPath(repoDir, newDate) {
		t.Fatalf("ensureSnapshotTarball() = %q, want new tarball path", path)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("old tarball still exists: %v", err)
	}
	if state.CachedTarballDate != newDate {
		t.Fatalf("CachedTarballDate = %q, want %q", state.CachedTarballDate, newDate)
	}
}

func TestRecoverInterruptedSnapshotInstallRestoresBackup(t *testing.T) {
	root := t.TempDir()
	repoDir := filepath.Join(root, "packages-index")
	backupDir := snapshotBackupDir(repoDir)
	if err := writeReadyTestRepo(backupDir); err != nil {
		t.Fatalf("writeReadyTestRepo() error = %v", err)
	}
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(repoDir, "partial"), []byte("partial"), 0644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	if err := recoverInterruptedSnapshotInstall(repoDir, nil); err != nil {
		t.Fatalf("recoverInterruptedSnapshotInstall() error = %v", err)
	}
	if !repoLooksReady(repoDir) {
		t.Fatalf("backup repository was not restored")
	}
	if _, err := os.Stat(backupDir); !os.IsNotExist(err) {
		t.Fatalf("backup directory still exists: %v", err)
	}
}

func writeTestSnapshot(path string) error {
	var buf bytes.Buffer
	zr, err := zstd.NewWriter(&buf)
	if err != nil {
		return err
	}
	tw := tar.NewWriter(zr)
	files := map[string]string{
		"packages-index/config.toml":                          "dist = \"https://example.invalid\"\n",
		"packages-index/entities/device/test-device.toml":     "[device]\nid = \"test-device\"\n",
		"packages-index/packages/board-image/test/1.0.0.toml": "format = \"v1\"\n",
	}
	for name, contents := range files {
		h := &tar.Header{Name: name, Mode: 0644, Size: int64(len(contents))}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		if _, err := tw.Write([]byte(contents)); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	if err := zr.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0644)
}

func writeReadyTestRepo(root string) error {
	files := map[string]string{
		"config.toml":                          "dist = \"https://example.invalid\"\n",
		"entities/device/test-device.toml":     "[device]\nid = \"test-device\"\n",
		"packages/board-image/test/1.0.0.toml": "format = \"v1\"\n",
	}
	for name, contents := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
	}
	return nil
}
