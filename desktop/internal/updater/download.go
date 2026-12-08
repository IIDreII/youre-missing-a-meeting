package updater

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ErrNoAsset means the release has no download for this platform.
var ErrNoAsset = errors.New("this release has no download for your system")

// ErrNoChecksum means the release's signed manifest lists no checksum for
// the asset, so it cannot be verified and is not installed.
var ErrNoChecksum = errors.New("this release has no checksum for its download")

// ErrChecksumMismatch means the downloaded file is not the one published.
var ErrChecksumMismatch = errors.New("the download did not match its checksum")

// ErrDownloadStalled means the download went too long without receiving
// anything and was given up.
var ErrDownloadStalled = errors.New("the download stopped making progress")

// max_download_bytes caps a download. Releases are a few tens of MB.
const max_download_bytes = 300 << 20

// asset_names lists the file names a platform's download can have, most
// preferred first. GoReleaser names files after the version without its
// "v"; the macOS and installer jobs use the tag as-is.
func asset_names(tag, goos, goarch string) []string {
	ver := strings.TrimPrefix(tag, "v")
	switch goos {
	case "windows":
		return []string{
			"ymm_" + tag + "_windows_" + goarch + "_installer.exe",
			"ymm_" + ver + "_windows_" + goarch + "_installer.exe",
		}
	case "darwin":
		return []string{
			"ymm_" + tag + "_darwin_" + goarch + ".tar.gz",
			"ymm_" + ver + "_darwin_" + goarch + ".tar.gz",
		}
	case "linux":
		return []string{
			"ymm_" + ver + "_linux_" + goarch + ".tar.gz",
			"ymm_" + tag + "_linux_" + goarch + ".tar.gz",
		}
	}
	return nil
}

// PickAsset returns the release asset to install on goos/goarch.
func PickAsset(rel Release, goos, goarch string) (Asset, bool) {
	for _, name := range asset_names(rel.Tag, goos, goarch) {
		if a, ok := rel.asset_named(name); ok {
			return a, true
		}
	}
	return Asset{}, false
}

// find_checksum reads "<sha256>  <name>" lines (sha256sum's format).
func find_checksum(body []byte, name string) (string, bool) {
	scanner := bufio.NewScanner(bytes.NewReader(body))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 2 {
			continue
		}
		if strings.TrimPrefix(fields[1], "*") == name && is_sha256(fields[0]) {
			return strings.ToLower(fields[0]), true
		}
	}
	return "", false
}

func is_sha256(s string) bool {
	if len(s) != 64 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// fetch_small GETs a checksum manifest or signature (at most 1 MB).
func fetch_small(ctx context.Context, url string) ([]byte, error) {
	resp, err := get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
}

func get(ctx context.Context, url string) (*http.Response, error) {
	return get_with(ctx, http_client, url)
}

// get_with is get with an explicit client.
func get_with(ctx context.Context, client *http.Client, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ymm-updater")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("download: HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

// ProgressFunc reports bytes written so far and the expected total (0 when
// unknown).
type ProgressFunc func(done, total int64)

// Downloaded is a download that verified: the file, and the SHA-256 it was
// verified against, so that it can be checked again before installing.
type Downloaded struct {
	Path   string
	SHA256 string
}

// Download fetches asset into dir, verifies it against the SHA-256 in the
// release's signed manifest (see signature.go) and returns the file with
// that checksum. dir is emptied first, so it only ever holds one download.
func Download(ctx context.Context, rel Release, asset Asset, dir string, progress ProgressFunc) (Downloaded, error) {
	want, err := expected_checksum(ctx, rel, asset)
	if err != nil {
		return Downloaded{}, err
	}
	if err = os.RemoveAll(dir); err != nil {
		return Downloaded{}, err
	}
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return Downloaded{}, err
	}
	name := filepath.Base(asset.Name)
	if name == "." || name == string(filepath.Separator) || name == ".." {
		return Downloaded{}, fmt.Errorf("bad asset name %q", asset.Name)
	}
	final := filepath.Join(dir, name)
	part := final + ".part"

	// The archive has no client timeout (see download_client), so a stalled
	// connection is given up here instead: the guard cancels this context
	// when nothing has arrived for download_stall (#210).
	parent := ctx
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var guard *stall_guard
	if download_stall > 0 {
		guard = new_stall_guard(ctx, cancel, download_stall)
	}
	resp, err := get_with(ctx, download_client, asset.URL)
	if err != nil {
		if parent.Err() == nil && ctx.Err() != nil {
			return Downloaded{}, ErrDownloadStalled
		}
		return Downloaded{}, err
	}
	defer resp.Body.Close()

	total := resp.ContentLength
	if total <= 0 {
		total = asset.Size
	}
	if total > max_download_bytes {
		return Downloaded{}, fmt.Errorf("download is too large (%d bytes)", total)
	}

	f, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return Downloaded{}, err
	}
	hash := sha256.New()
	counter := &progress_writer{total: total, report: progress}
	_, copy_err := io.Copy(io.MultiWriter(f, hash, counter), io.LimitReader(guard.wrap(resp.Body), max_download_bytes+1))
	close_err := f.Close()
	if copy_err == nil {
		copy_err = close_err
	}
	if copy_err == nil && counter.done > max_download_bytes {
		copy_err = errors.New("download is too large")
	}
	if copy_err != nil && parent.Err() == nil && ctx.Err() != nil {
		// The caller is still waiting: the stall guard gave up.
		copy_err = ErrDownloadStalled
	}
	if copy_err != nil {
		os.Remove(part)
		return Downloaded{}, copy_err
	}
	sum := hex.EncodeToString(hash.Sum(nil))
	if sum != want {
		os.Remove(part)
		return Downloaded{}, ErrChecksumMismatch
	}
	if err = os.Rename(part, final); err != nil {
		os.Remove(part)
		return Downloaded{}, err
	}
	return Downloaded{Path: final, SHA256: sum}, nil
}

// file_sha256 is the SHA-256 of the file at path, as hex.
func file_sha256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// download_stall is how long the update download may go without receiving
// anything before it is given up (#210).
var download_stall = 60 * time.Second

// stall_guard gives up a download that makes no progress for stall: every
// read restarts a timer, and when it runs out the download's context is
// cancelled, which fails the request or the read in progress.
type stall_guard struct {
	stall  time.Duration
	cancel context.CancelFunc
	timer  *time.Timer
}

// new_stall_guard starts watching ctx, which cancel cancels.
func new_stall_guard(ctx context.Context, cancel context.CancelFunc, stall time.Duration) *stall_guard {
	g := &stall_guard{stall: stall, cancel: cancel, timer: time.NewTimer(stall)}
	go func() {
		select {
		case <-g.timer.C:
			cancel()
		case <-ctx.Done():
		}
	}()
	return g
}

// wrap returns body as a reader whose every read restarts the guard's timer.
// A guard with no stall wraps nothing.
func (g *stall_guard) wrap(body io.Reader) io.Reader {
	if g == nil {
		return body
	}
	return &stall_read{guard: g, body: body}
}

type stall_read struct {
	guard *stall_guard
	body  io.Reader
}

func (r *stall_read) Read(p []byte) (int, error) {
	if !r.guard.timer.Stop() {
		// The timer fired. If the guard's goroutine took it, the download is
		// already cancelled and the read below fails; never wait for it.
		select {
		case <-r.guard.timer.C:
		default:
		}
	}
	r.guard.timer.Reset(r.guard.stall)
	return r.body.Read(p)
}

type progress_writer struct {
	done, total int64
	report      ProgressFunc
}

func (p *progress_writer) Write(b []byte) (int, error) {
	p.done += int64(len(b))
	if p.report != nil {
		p.report(p.done, p.total)
	}
	return len(b), nil
}
