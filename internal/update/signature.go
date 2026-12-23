package update

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	_ "embed"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

const (
	sumsAsset      = "SHA256SUMS"
	signatureAsset = "SHA256SUMS.sig"
	// maxSidecar limits the size of the two files above.
	maxSidecar = 1 << 20
)

// releaseKeys holds the public keys that may sign releases, in PEM format.
//
//go:embed release.pub
var releaseKeys []byte

// signedProvider finds releases on GitHub and checks their signature. Checksums
// alone only detect damage: whoever can replace a release file can replace them
// as well.
//
// A release that fails the check is still returned, so that the user hears about
// it, but without a Verification. The caller must not install it.
type signedProvider struct {
	*github.Provider
	client *http.Client
	keys   []ed25519.PublicKey

	// Set by each Check. The service only runs one at a time.
	sumsURL      string
	signatureURL string
	problem      error
}

func newProvider(client *http.Client) (*signedProvider, error) {
	keys, err := parseKeys(releaseKeys)
	if err != nil {
		return nil, err
	}
	p := &signedProvider{client: client, keys: keys}
	p.Provider, err = github.New(github.Config{
		Repository:   repository,
		BaseURL:      apiBase,
		AssetMatcher: p.match,
		HTTPClient:   client,
	})
	return p, err
}

// match selects the archive to download, and notes where its signature is.
func (p *signedProvider) match(req updater.CheckRequest, assets []github.ReleaseAsset) int {
	for _, a := range assets {
		switch a.Name {
		case sumsAsset:
			p.sumsURL = a.URL
		case signatureAsset:
			p.signatureURL = a.URL
		}
	}
	return matchAsset(req, assets)
}

func (p *signedProvider) Check(ctx context.Context, req updater.CheckRequest) (*updater.Release, error) {
	p.sumsURL, p.signatureURL, p.problem = "", "", nil
	rel, err := p.Provider.Check(ctx, req)
	if err != nil || rel == nil {
		return rel, err
	}
	digest, err := p.digest(ctx, rel)
	if err != nil {
		rel.Verification = nil
		p.problem = fmt.Errorf("release %s: %w", rel.Version, err)
		return rel, nil
	}
	rel.Verification = &updater.Verification{DigestAlgo: "sha256", Digest: digest}
	return rel, nil
}

// digest returns the signed checksum of the release's archive.
func (p *signedProvider) digest(ctx context.Context, rel *updater.Release) ([]byte, error) {
	if p.sumsURL == "" || p.signatureURL == "" {
		return nil, errors.New("not signed")
	}
	sums, err := p.fetch(ctx, p.sumsURL)
	if err != nil {
		return nil, err
	}
	signature, err := p.fetch(ctx, p.signatureURL)
	if err != nil {
		return nil, err
	}
	tag, _ := rel.Metadata["github.release.tag"].(string)
	if !verified(p.keys, tag, sums, signature) {
		return nil, errors.New("the signature is not valid")
	}
	return checksum(string(sums), rel.Artifact.Filename)
}

func (p *signedProvider) fetch(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/octet-stream")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxSidecar))
}

// verified reports whether one of the keys signed the checksums of a release.
// The tag is signed as well, so that the files of an old release cannot be
// offered as a new version. Keep in sync with scripts/sign-release.sh.
func verified(keys []ed25519.PublicKey, tag string, sums, signature []byte) bool {
	message := append([]byte("devices "+tag+"\n"), sums...)
	for _, key := range keys {
		if ed25519.Verify(key, message, signature) {
			return true
		}
	}
	return false
}

// checksum finds a file in the output of sha256sum.
func checksum(sums, name string) ([]byte, error) {
	for line := range strings.Lines(sums) {
		sum, file, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok || strings.TrimLeft(file, " *") != name {
			continue
		}
		digest, err := hex.DecodeString(sum)
		if err != nil || len(digest) != 32 {
			return nil, fmt.Errorf("damaged checksum of %s", name)
		}
		return digest, nil
	}
	return nil, fmt.Errorf("no checksum of %s", name)
}

// parseKeys reads Ed25519 public keys in PEM format. Text around them is ignored.
func parseKeys(data []byte) ([]ed25519.PublicKey, error) {
	var keys []ed25519.PublicKey
	for {
		var block *pem.Block
		block, data = pem.Decode(data)
		if block == nil {
			return keys, nil
		}
		key, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("release key: %w", err)
		}
		ed, ok := key.(ed25519.PublicKey)
		if !ok {
			return nil, fmt.Errorf("release key: want Ed25519, got %T", key)
		}
		keys = append(keys, ed)
	}
}
