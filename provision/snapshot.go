package provision

import (
	"archive/tar"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

const (
	DefaultSnapshotBaseURL        = "https://gitee.com/ruyisdk/packages-index/releases"
	snapshotFileName              = "images.tar.zstd"
	snapshotLookbackDays          = 366
	snapshotDateMarker            = ".ruyi-snapshot-date"
	snapshotStateFileSuffix       = ".snapshot-state.json"
	snapshotTarballDirSuffix      = ".tarballs"
	snapshotBackupDirSuffix       = ".backup"
	snapshotNotFoundCurrentDayTTL = time.Hour
)

var snapshotDateLocation = time.FixedZone("Asia/Shanghai", 8*60*60)

type snapshotState struct {
	ExtractedDate     string            `json:"extracted_date,omitempty"`
	CachedTarballDate string            `json:"cached_tarball_date,omitempty"`
	NotFound          map[string]string `json:"not_found,omitempty"`
}

type snapshotCandidate struct {
	Date       time.Time
	DateString string
	URL        string
}

// EnsureRepo downloads a packages-index release snapshot if repoDir is missing.
func EnsureRepo(repoDir, snapshotBaseURL string) error {
	return EnsureRepoWithProgress(repoDir, snapshotBaseURL, nil)
}

// EnsureRepoWithProgress downloads and extracts the latest available snapshot.
func EnsureRepoWithProgress(repoDir, snapshotBaseURL string, statusChan chan<- string) error {
	return ensureRepoWithProgressAt(repoDir, snapshotBaseURL, statusChan, time.Now())
}

func ensureRepoWithProgressAt(repoDir, snapshotBaseURL string, statusChan chan<- string, now time.Time) error {
	if snapshotBaseURL == "" {
		snapshotBaseURL = DefaultSnapshotBaseURL
	}
	parentDir := filepath.Dir(repoDir)
	if err := os.MkdirAll(parentDir, 0755); err != nil {
		return fmt.Errorf("create parent dir: %w", err)
	}
	if err := recoverInterruptedSnapshotInstall(repoDir, statusChan); err != nil {
		return err
	}
	cleanupSnapshotWorkDirs(parentDir)

	state := loadSnapshotState(repoDir)
	ready := repoLooksReady(repoDir)
	localDate := localSnapshotDate(repoDir, state)
	candidate, err := latestAvailableSnapshot(snapshotBaseURL, snapshotStartDate(now), now, repoDir, &state, statusChan)
	if err != nil {
		if ready {
			sendStatus(statusChan, "Using existing repository snapshot; latest snapshot check failed: "+err.Error())
			return nil
		}
		return err
	}
	if ready && localDate == candidate.DateString {
		state.ExtractedDate = candidate.DateString
		if err := writeSnapshotDateMarker(repoDir, candidate.DateString); err != nil {
			return err
		}
		if err := saveSnapshotState(repoDir, state); err != nil {
			return err
		}
		sendStatus(statusChan, "Repository snapshot "+candidate.DateString+" already exists")
		return nil
	}
	if ready && localDate == "" {
		sendStatus(statusChan, "Existing repository has no snapshot marker; using it as-is")
		return nil
	}

	tmpDir, err := os.MkdirTemp(parentDir, ".packages-index-snapshot-*")
	if err != nil {
		return fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	snapshotPath, err := ensureSnapshotTarball(repoDir, candidate, &state, statusChan)
	if err != nil {
		return err
	}

	extractDir := filepath.Join(tmpDir, "extract")
	if err := os.MkdirAll(extractDir, 0755); err != nil {
		return fmt.Errorf("create extract dir: %w", err)
	}
	sendStatus(statusChan, "Extracting repository snapshot...")
	if err := extractTarZstd(snapshotPath, extractDir); err != nil {
		return fmt.Errorf("extract snapshot: %w", err)
	}

	root, err := findSnapshotRoot(extractDir)
	if err != nil {
		return err
	}
	if err := writeSnapshotDateMarker(root, candidate.DateString); err != nil {
		return err
	}
	if err := installSnapshotRoot(root, repoDir, statusChan); err != nil {
		return fmt.Errorf("install snapshot: %w", err)
	}
	state.ExtractedDate = candidate.DateString
	state.CachedTarballDate = candidate.DateString
	if err := writeSnapshotDateMarker(repoDir, candidate.DateString); err != nil {
		return err
	}
	if err := saveSnapshotState(repoDir, state); err != nil {
		return err
	}
	sendStatus(statusChan, fmt.Sprintf("Repository snapshot %s installed", candidate.DateString))
	return nil
}

func repoLooksReady(repoDir string) bool {
	if info, err := os.Stat(repoDir); err != nil || !info.IsDir() {
		return false
	}
	for _, rel := range []string{"config.toml", "entities", "packages"} {
		if _, err := os.Stat(filepath.Join(repoDir, rel)); err != nil {
			return false
		}
	}
	return true
}

func localSnapshotDate(repoDir string, state snapshotState) string {
	data, err := os.ReadFile(filepath.Join(repoDir, snapshotDateMarker))
	if err == nil {
		if date := strings.TrimSpace(string(data)); date != "" {
			return date
		}
	}
	return state.ExtractedDate
}

func writeSnapshotDateMarker(repoDir, dateString string) error {
	return os.WriteFile(filepath.Join(repoDir, snapshotDateMarker), []byte(dateString+"\n"), 0644)
}

func snapshotStartDate(now time.Time) time.Time {
	localNow := now.In(snapshotDateLocation)
	return time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, snapshotDateLocation)
}

func snapshotStatePath(repoDir string) string {
	return filepath.Clean(repoDir) + snapshotStateFileSuffix
}

func snapshotTarballDir(repoDir string) string {
	return filepath.Clean(repoDir) + snapshotTarballDirSuffix
}

func snapshotBackupDir(repoDir string) string {
	return filepath.Clean(repoDir) + snapshotBackupDirSuffix
}

func snapshotTarballPath(repoDir, dateString string) string {
	return filepath.Join(snapshotTarballDir(repoDir), "images-"+dateString+".tar.zstd")
}

func loadSnapshotState(repoDir string) snapshotState {
	data, err := os.ReadFile(snapshotStatePath(repoDir))
	if err != nil {
		return snapshotState{NotFound: make(map[string]string)}
	}
	var state snapshotState
	if err := json.Unmarshal(data, &state); err != nil {
		return snapshotState{NotFound: make(map[string]string)}
	}
	if state.NotFound == nil {
		state.NotFound = make(map[string]string)
	}
	return state
}

func saveSnapshotState(repoDir string, state snapshotState) error {
	if repoDir == "" {
		return nil
	}
	if len(state.NotFound) == 0 {
		state.NotFound = nil
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	path := snapshotStatePath(repoDir)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, append(data, '\n'), 0644); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func shouldSkipMissingSnapshot(dateString, currentDateString string, now time.Time, state *snapshotState) bool {
	if state == nil || state.NotFound == nil {
		return false
	}
	checkedAtString, ok := state.NotFound[dateString]
	if !ok {
		return false
	}
	checkedAt, err := time.Parse(time.RFC3339, checkedAtString)
	if err != nil {
		return false
	}
	if dateString == currentDateString {
		return now.Sub(checkedAt) < snapshotNotFoundCurrentDayTTL
	}
	checkedDateString := snapshotStartDate(checkedAt).Format("20060102")
	return checkedDateString > dateString
}

func recordMissingSnapshot(repoDir string, state *snapshotState, dateString string, now time.Time) error {
	if state == nil {
		return nil
	}
	if state.NotFound == nil {
		state.NotFound = make(map[string]string)
	}
	state.NotFound[dateString] = now.In(snapshotDateLocation).Format(time.RFC3339)
	return saveSnapshotState(repoDir, *state)
}

func ensureSnapshotTarball(repoDir string, candidate snapshotCandidate, state *snapshotState, statusChan chan<- string) (string, error) {
	tarballDir := snapshotTarballDir(repoDir)
	if err := os.MkdirAll(tarballDir, 0755); err != nil {
		return "", fmt.Errorf("create snapshot tarball cache: %w", err)
	}
	tarballPath := snapshotTarballPath(repoDir, candidate.DateString)
	if info, err := os.Stat(tarballPath); err == nil && info.Size() > 0 {
		sendStatus(statusChan, "Using cached repository snapshot "+candidate.DateString)
		if state != nil {
			state.CachedTarballDate = candidate.DateString
			if err := saveSnapshotState(repoDir, *state); err != nil {
				return "", err
			}
		}
		cleanupOldSnapshotTarballs(repoDir, candidate.DateString)
		return tarballPath, nil
	}

	tmpPath := tarballPath + ".download"
	_ = os.Remove(tmpPath)
	client := &http.Client{Timeout: 5 * time.Minute}
	sendStatus(statusChan, "Downloading "+candidate.URL)
	if err := downloadFile(client, candidate.URL, tmpPath, statusChan); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := os.Rename(tmpPath, tarballPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("store snapshot tarball: %w", err)
	}
	if state != nil {
		state.CachedTarballDate = candidate.DateString
		if err := saveSnapshotState(repoDir, *state); err != nil {
			return "", err
		}
	}
	cleanupOldSnapshotTarballs(repoDir, candidate.DateString)
	return tarballPath, nil
}

func cleanupOldSnapshotTarballs(repoDir, keepDate string) {
	entries, err := os.ReadDir(snapshotTarballDir(repoDir))
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		dateString := snapshotDateFromTarballName(entry.Name())
		if dateString == "" || dateString == keepDate {
			continue
		}
		_ = os.Remove(filepath.Join(snapshotTarballDir(repoDir), entry.Name()))
	}
}

func snapshotDateFromTarballName(name string) string {
	if !strings.HasPrefix(name, "images-") || !strings.HasSuffix(name, ".tar.zstd") {
		return ""
	}
	dateString := strings.TrimSuffix(strings.TrimPrefix(name, "images-"), ".tar.zstd")
	if len(dateString) != len("20060102") {
		return ""
	}
	for _, ch := range dateString {
		if ch < '0' || ch > '9' {
			return ""
		}
	}
	return dateString
}

func recoverInterruptedSnapshotInstall(repoDir string, statusChan chan<- string) error {
	backupDir := snapshotBackupDir(repoDir)
	info, err := os.Stat(backupDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect repository snapshot backup: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("repository snapshot backup path is not a directory: %s", backupDir)
	}

	if repoLooksReady(repoDir) {
		sendStatus(statusChan, "Cleaning up interrupted repository snapshot replacement...")
		return os.RemoveAll(backupDir)
	}
	if repoLooksReady(backupDir) {
		sendStatus(statusChan, "Restoring repository snapshot interrupted during replacement...")
		if err := os.RemoveAll(repoDir); err != nil {
			return fmt.Errorf("remove incomplete repository snapshot: %w", err)
		}
		if err := os.Rename(backupDir, repoDir); err != nil {
			return fmt.Errorf("restore repository snapshot backup: %w", err)
		}
		return nil
	}
	return os.RemoveAll(backupDir)
}

func cleanupSnapshotWorkDirs(parentDir string) {
	entries, err := os.ReadDir(parentDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), ".packages-index-snapshot-") {
			continue
		}
		_ = os.RemoveAll(filepath.Join(parentDir, entry.Name()))
	}
}

func installSnapshotRoot(root, repoDir string, statusChan chan<- string) error {
	if !repoLooksReady(root) {
		return fmt.Errorf("snapshot root is not a packages-index repository")
	}
	backupDir := snapshotBackupDir(repoDir)
	if err := os.RemoveAll(backupDir); err != nil {
		return fmt.Errorf("remove old snapshot backup: %w", err)
	}
	if _, err := os.Stat(repoDir); err == nil {
		sendStatus(statusChan, "Replacing repository snapshot...")
		if err := os.Rename(repoDir, backupDir); err != nil {
			return fmt.Errorf("backup current repository snapshot: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect repository snapshot: %w", err)
	}

	if err := os.Rename(root, repoDir); err != nil {
		if repoLooksReady(backupDir) {
			_ = os.RemoveAll(repoDir)
			_ = os.Rename(backupDir, repoDir)
		}
		return fmt.Errorf("replace repository snapshot: %w", err)
	}
	if err := os.RemoveAll(backupDir); err != nil {
		return fmt.Errorf("remove repository snapshot backup: %w", err)
	}
	return nil
}

func downloadLatestSnapshot(snapshotBaseURL, dest string, statusChan chan<- string) (time.Time, error) {
	return downloadLatestSnapshotFromDate(snapshotBaseURL, dest, statusChan, time.Now())
}

func downloadLatestSnapshotFromDate(snapshotBaseURL, dest string, statusChan chan<- string, start time.Time) (time.Time, error) {
	candidate, err := latestAvailableSnapshot(snapshotBaseURL, snapshotStartDate(start), start, "", nil, statusChan)
	if err != nil {
		return time.Time{}, err
	}
	client := &http.Client{Timeout: 5 * time.Minute}
	sendStatus(statusChan, "Downloading "+candidate.URL)
	if err := downloadFile(client, candidate.URL, dest, statusChan); err != nil {
		return time.Time{}, err
	}
	return candidate.Date, nil
}

func latestAvailableSnapshot(snapshotBaseURL string, start, now time.Time, repoDir string, state *snapshotState, statusChan chan<- string) (snapshotCandidate, error) {
	client := &http.Client{Timeout: 5 * time.Minute}
	currentDateString := snapshotStartDate(now).Format("20060102")
	if state != nil && state.NotFound == nil {
		state.NotFound = make(map[string]string)
	}
	var lastErr error
	for offset := 0; offset < snapshotLookbackDays; offset++ {
		date := start.AddDate(0, 0, -offset)
		dateString := date.Format("20060102")
		url := SnapshotURL(snapshotBaseURL, date)
		if shouldSkipMissingSnapshot(dateString, currentDateString, now, state) {
			continue
		}
		sendStatus(statusChan, fmt.Sprintf("Checking snapshot %s...", dateString))
		found, err := snapshotExists(client, url)
		if err != nil {
			lastErr = err
			continue
		}
		if !found {
			if err := recordMissingSnapshot(repoDir, state, dateString, now); err != nil {
				return snapshotCandidate{}, err
			}
			continue
		}
		if state != nil {
			delete(state.NotFound, dateString)
		}
		return snapshotCandidate{Date: date, DateString: dateString, URL: url}, nil
	}
	if lastErr != nil {
		return snapshotCandidate{}, fmt.Errorf("failed to find packages-index snapshot: %w", lastErr)
	}
	return snapshotCandidate{}, fmt.Errorf("no packages-index snapshot found in the last %d days", snapshotLookbackDays)
}

func SnapshotURL(snapshotBaseURL string, date time.Time) string {
	base := snapshotReleaseBaseURL(snapshotBaseURL)
	if base == "" {
		base = DefaultSnapshotBaseURL
	}
	return fmt.Sprintf("%s/download/%s/%s", base, date.Format("20060102"), snapshotFileName)
}

func snapshotReleaseBaseURL(snapshotBaseURL string) string {
	base := strings.TrimRight(snapshotBaseURL, "/")
	if idx := strings.LastIndex(base, "/download/"); idx >= 0 {
		return base[:idx]
	}
	return strings.TrimSuffix(base, "/download")
}

func snapshotExists(client *http.Client, url string) (bool, error) {
	req, err := http.NewRequest(http.MethodHead, url, nil)
	if err != nil {
		return false, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	if resp.StatusCode == http.StatusMethodNotAllowed {
		return true, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, fmt.Errorf("%s returned %s", url, resp.Status)
	}
	return true, nil
}

func downloadFile(client *http.Client, url, dest string, statusChan chan<- string) error {
	resp, err := client.Get(url)
	if err != nil {
		return fmt.Errorf("download snapshot: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("snapshot disappeared: %s", url)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("download snapshot: %s returned %s", url, resp.Status)
	}

	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()

	var reader io.Reader = resp.Body
	if statusChan != nil && resp.ContentLength > 0 {
		reader = &downloadProgressReader{r: resp.Body, total: resp.ContentLength, statusChan: statusChan}
	}
	if _, err := io.Copy(out, reader); err != nil {
		return fmt.Errorf("write snapshot: %w", err)
	}
	return nil
}

type downloadProgressReader struct {
	r          io.Reader
	read       int64
	total      int64
	lastUpdate time.Time
	statusChan chan<- string
}

func (r *downloadProgressReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	if n > 0 {
		r.read += int64(n)
		if time.Since(r.lastUpdate) >= 500*time.Millisecond || r.read == r.total {
			pct := float64(r.read) * 100 / float64(r.total)
			sendStatus(r.statusChan, fmt.Sprintf("Downloading snapshot... %.1f%%", pct))
			r.lastUpdate = time.Now()
		}
	}
	return n, err
}

func extractTarZstd(src, dest string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	zr, err := zstd.NewReader(f)
	if err != nil {
		return err
	}
	defer zr.Close()
	return extractTarStream(zr, dest)
}

func extractTarStream(r io.Reader, dest string) error {
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		rel, ok, err := unpackRawPath(h.Name, 0)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		path, err := safeDest(dest, rel)
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(path, os.FileMode(h.Mode)&0777); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				return err
			}
			out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(h.Mode)&0777)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				return err
			}
			if strings.Contains(h.Linkname, "..") || filepath.IsAbs(h.Linkname) {
				return fmt.Errorf("archive symlink %q escapes destination", h.Name)
			}
			if err := os.Symlink(h.Linkname, path); err != nil && !os.IsExist(err) {
				return err
			}
		}
	}
}

func findSnapshotRoot(extractDir string) (string, error) {
	if repoLooksReady(extractDir) {
		return extractDir, nil
	}
	entries, err := os.ReadDir(extractDir)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		candidate := filepath.Join(extractDir, entry.Name())
		if repoLooksReady(candidate) {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("snapshot does not contain a packages-index root")
}

func sendStatus(statusChan chan<- string, msg string) {
	if statusChan == nil {
		return
	}
	select {
	case statusChan <- msg:
	default:
	}
}
