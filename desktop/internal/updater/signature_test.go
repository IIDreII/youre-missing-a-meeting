package updater

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/testing/ca"
	"github.com/sigstore/sigstore-go/pkg/tlog"
	"github.com/sigstore/sigstore-go/pkg/verify"
)

// test_sigstore makes a virtual Sigstore (Fulcio, Rekor, CT log and
// timestamp authority) and makes the updater trust only it for the rest of
// the test. Its certificates carry no signed certificate timestamps, so
// the SCT requirement is off while it is in use.
func test_sigstore(t *testing.T) *ca.VirtualSigstore {
	t.Helper()
	vs, err := ca.NewVirtualSigstore()
	if err != nil {
		t.Fatal(err)
	}
	load_trust_root = func(context.Context) (root.TrustedMaterial, func(), error) {
		return vs, func() {}, nil
	}
	parse_bundle = parse_test_bundle
	sct_threshold = 0
	t.Cleanup(func() {
		load_trust_root = default_load_trust_root
		parse_bundle = parse_bundle_json
		sct_threshold = 1
	})
	return vs
}

// sign_manifest returns the bundle the release workflow would publish for
// manifest, signed as identity by issuer. sigstore-go's virtual Sigstore
// does not expose everything a serialized bundle needs (the Rekor signed
// entry timestamp), so the "bundle" is an opaque token that the test
// parser, installed by test_sigstore, maps back to the signed entity.
func sign_manifest(t *testing.T, vs *ca.VirtualSigstore, identity, issuer string, manifest []byte) []byte {
	t.Helper()
	entity, err := vs.Sign(identity, issuer, manifest)
	if err != nil {
		t.Fatal(err)
	}
	token := []byte(fmt.Sprintf("test-bundle-%d", len(test_entities)))
	test_entities[string(token)] = entity
	return token
}

// test_entities are the entities sign_manifest made, by token.
var test_entities = map[string]verify.SignedEntity{}

func parse_test_bundle(data []byte) (verify.SignedEntity, error) {
	if entity, ok := test_entities[string(data)]; ok {
		return entity, nil
	}
	return parse_bundle_json(data)
}

func TestReleaseIdentity(t *testing.T) {
	want := "https://github.com/dirtybirthdaycake/youre-missing-a-meeting/.github/workflows/release.yml@refs/tags/v1.2.3"
	if got := release_identity("v1.2.3"); got != want {
		t.Errorf("release_identity = %q, want %q", got, want)
	}
	if release_oidc_issuer != "https://token.actions.githubusercontent.com" {
		t.Errorf("issuer = %q", release_oidc_issuer)
	}
}

func TestVerifyManifest(t *testing.T) {
	vs := test_sigstore(t)
	manifest := []byte("abc  ymm_v1.2.3_darwin_arm64.tar.gz\n")
	good_identity := release_identity("v1.2.3")
	good := sign_manifest(t, vs, good_identity, release_oidc_issuer, manifest)
	trust, stop, err := load_trust_root(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	if err = verify_manifest(manifest, good, "v1.2.3", trust); err != nil {
		t.Fatalf("valid bundle: %v", err)
	}

	cases := map[string]struct {
		manifest []byte
		bundle   []byte
		tag      string
	}{
		"tampered manifest": {append([]byte("x"), manifest...), good, "v1.2.3"},
		"different tag":     {manifest, good, "v1.2.4"},
		"wrong workflow": {manifest, sign_manifest(t, vs,
			"https://github.com/dirtybirthdaycake/youre-missing-a-meeting/.github/workflows/ci.yml@refs/tags/v1.2.3",
			release_oidc_issuer, manifest), "v1.2.3"},
		"wrong repository": {manifest, sign_manifest(t, vs,
			"https://github.com/someone-else/youre-missing-a-meeting/.github/workflows/release.yml@refs/tags/v1.2.3",
			release_oidc_issuer, manifest), "v1.2.3"},
		"branch ref": {manifest, sign_manifest(t, vs,
			"https://github.com/dirtybirthdaycake/youre-missing-a-meeting/.github/workflows/release.yml@refs/heads/main",
			release_oidc_issuer, manifest), "v1.2.3"},
		"wrong issuer": {manifest, sign_manifest(t, vs, good_identity, "https://accounts.example.com", manifest), "v1.2.3"},
		"not a bundle": {manifest, []byte("not json"), "v1.2.3"},
		"empty bundle": {manifest, []byte("{}"), "v1.2.3"},
	}
	for label, c := range cases {
		if err := verify_manifest(c.manifest, c.bundle, c.tag, trust); !errors.Is(err, ErrBadSignature) {
			t.Errorf("%s: err = %v, want ErrBadSignature", label, err)
		}
	}

	// Signed by a different Sigstore than the one trusted.
	other := test_sigstore(t)
	if err = verify_manifest(manifest, sign_manifest(t, other, good_identity, release_oidc_issuer, manifest), "v1.2.3", trust); !errors.Is(err, ErrBadSignature) {
		t.Errorf("untrusted Sigstore: err = %v", err)
	}
}

// The signing certificate must carry a signed certificate timestamp
// (#203). sigstore-go's virtual Sigstore issues none, so a bundle signed
// with it is what a certificate that was never logged looks like: with the
// requirement on, it is refused.
func TestVerify_RequiresSignedCertificateTimestamps(t *testing.T) {
	if sct_threshold != 1 {
		t.Fatalf("SCT threshold = %d, want 1", sct_threshold)
	}
	vs := test_sigstore(t)
	sct_threshold = 1
	manifest := []byte("abc  ymm_v1.2.3_darwin_arm64.tar.gz\n")
	good := sign_manifest(t, vs, release_identity("v1.2.3"), release_oidc_issuer, manifest)
	trust, stop, err := load_trust_root(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	err = verify_manifest(manifest, good, "v1.2.3", trust)
	if !errors.Is(err, ErrBadSignature) || !strings.Contains(err.Error(), "SCT") {
		t.Errorf("a certificate without a signed certificate timestamp: err = %v, want ErrBadSignature about SCTs", err)
	}
}

// TestLive_LatestReleaseStillVerifies checks the real latest release the
// way the updater does: the public Sigstore trust root, with the signed
// certificate timestamp requirement on. It needs the network, so it runs
// only when asked:
//
//	YMM_LIVE_SIGSTORE=1 go test ./internal/updater -run TestLive -v
func TestLive_LatestReleaseStillVerifies(t *testing.T) {
	if os.Getenv("YMM_LIVE_SIGSTORE") == "" {
		t.Skip("set YMM_LIVE_SIGSTORE=1 to verify the latest release with the real Sigstore")
	}
	user_cache_dir = func() (string, error) { return t.TempDir(), nil }
	t.Cleanup(func() { user_cache_dir = os.UserCacheDir })

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	rel, err := LatestRelease(ctx)
	if err != nil {
		t.Fatal(err)
	}
	asset, ok := PickAsset(rel, runtime.GOOS, runtime.GOARCH)
	if !ok {
		t.Skipf("release %s has no download for %s/%s", rel.Tag, runtime.GOOS, runtime.GOARCH)
	}
	sum, err := expected_checksum(ctx, rel, asset)
	if err != nil {
		t.Fatalf("%s: %v", rel.Tag, err)
	}
	if !is_sha256(sum) {
		t.Errorf("checksum %q for %s is not a SHA-256", sum, asset.Name)
	}
	t.Logf("release %s: %s verified (SHA-256 %s) with signed certificate timestamps required", rel.Tag, asset.Name, sum)
}

func TestDefaultLoadTrustRoot_Fails(t *testing.T) {
	// No cache directory.
	user_cache_dir = func() (string, error) { return "", errors.New("no cache dir") }
	t.Cleanup(func() { user_cache_dir = os.UserCacheDir })
	if _, _, err := default_load_trust_root(context.Background()); err == nil {
		t.Error("expected an error without a cache dir")
	}

	// TUF repository unreachable.
	dir := t.TempDir()
	user_cache_dir = func() (string, error) { return dir, nil }
	tuf_fetcher = failing_fetcher{}
	t.Cleanup(func() { tuf_fetcher = nil })
	if _, _, err := default_load_trust_root(context.Background()); err == nil {
		t.Error("expected an error with an unreachable TUF repository")
	}
}

type failing_fetcher struct{}

func (failing_fetcher) DownloadFile(string, int64, time.Duration) ([]byte, error) {
	return nil, errors.New("offline")
}

// without_log is an entity with its transparency log entries removed.
type without_log struct{ *ca.TestEntity }

func (without_log) TlogEntries() ([]*tlog.Entry, error) { return nil, nil }

func (without_log) HasInclusionPromise() bool { return false }

func TestVerifyManifest_NeedsTransparencyLog(t *testing.T) {
	vs := test_sigstore(t)
	manifest := []byte("abc  file\n")
	entity, err := vs.Sign(release_identity("v1.2.3"), release_oidc_issuer, manifest)
	if err != nil {
		t.Fatal(err)
	}
	test_entities["no-log"] = without_log{entity}
	trust, stop, _ := load_trust_root(context.Background())
	defer stop()
	if err = verify_manifest(manifest, []byte("no-log"), "v1.2.3", trust); !errors.Is(err, ErrBadSignature) {
		t.Errorf("entity without a log entry: err = %v", err)
	}
}
