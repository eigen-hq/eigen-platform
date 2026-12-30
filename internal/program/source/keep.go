package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/eigen-hq/eigen-platform/internal/oci"
)

const (
	// Whole is the file beside images that all came from the backup target.
	Whole = "whole"
	// NoneKept is what put says when they did not.
	NoneKept = "none"
)

// splitDigest takes repo@digest apart; its folder is the digest's hex part.
func splitDigest(ref string) (repo, digest, folder string, err error) {
	repo, digest, ok := strings.Cut(ref, "@")
	if !ok || repo == "" || !oci.ValidDigest(digest) {
		return "", "", "", fmt.Errorf("%q is not repo@digest", ref)
	}
	return repo, digest, strings.TrimPrefix(digest, "sha256:"), nil
}

// keep writes each image of refs as an OCI layout below dir, as push takes one.
func keep(ctx context.Context, r *oci.Registry, dir string, refs []string) error {
	for _, ref := range refs {
		repo, digest, folder, err := splitDigest(ref)
		if err != nil {
			return err
		}
		k := &keeper{r: r, repo: repo, dir: filepath.Join(dir, folder)}
		if err := os.MkdirAll(filepath.Join(k.dir, "blobs", "sha256"), 0o755); err != nil {
			return err
		}
		media, size, err := k.manifest(ctx, digest)
		if err != nil {
			return fmt.Errorf("%s: %w", ref, err)
		}
		index, err := json.Marshal(oci.Manifest{SchemaVersion: 2, MediaType: oci.MediaIndex, Manifests: []oci.Descriptor{{MediaType: media, Digest: digest, Size: size}}})
		if err != nil {
			return err
		}
		for name, body := range map[string][]byte{"index.json": index, "oci-layout": []byte(`{"imageLayoutVersion":"1.0.0"}`)} {
			if err := os.WriteFile(filepath.Join(k.dir, name), body, 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

type keeper struct {
	r         *oci.Registry
	repo, dir string
}

// manifest writes a manifest or index with all it names, and tells its kind
// and size.
func (k *keeper) manifest(ctx context.Context, digest string) (string, int64, error) {
	body, err := k.r.ManifestBody(ctx, k.repo, digest)
	if err != nil {
		return "", 0, err
	}
	var m oci.Manifest
	if err := json.Unmarshal(body, &m); err != nil {
		return "", 0, fmt.Errorf("manifest %s: %w", digest, err)
	}
	for _, c := range m.Manifests {
		if _, _, err := k.manifest(ctx, c.Digest); err != nil {
			return "", 0, err
		}
	}
	blobs := m.Layers
	if m.Config != nil {
		blobs = append([]oci.Descriptor{*m.Config}, blobs...)
	}
	for _, d := range blobs {
		if err := k.blob(ctx, d); err != nil {
			return "", 0, err
		}
	}
	name, err := blobPath(digest)
	if err != nil {
		return "", 0, err
	}
	media := m.MediaType
	if media == "" {
		if media = oci.MediaImage; m.Manifests != nil {
			media = oci.MediaIndex
		}
	}
	return media, int64(len(body)), os.WriteFile(filepath.Join(k.dir, name), body, 0o644)
}

func (k *keeper) blob(ctx context.Context, d oci.Descriptor) error {
	name, err := blobPath(d.Digest)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(k.dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil // two images share it
	}
	if err != nil {
		return err
	}
	body, err := k.r.Blob(ctx, k.repo, d)
	if err == nil {
		_, err = io.Copy(f, body)
		_ = body.Close()
	}
	return errors.Join(err, f.Close())
}

// putBack pushes what keep wrote of refs back into the registry, each under a tag
// of its own: the registry lets go of what no tag leads to. Without the file
// Whole in dir the backup target did not hold all of them, and it says
// NoneKept.
func putBack(ctx context.Context, r *oci.Registry, dir string, refs []string) error {
	if _, err := os.Stat(filepath.Join(dir, Whole)); err != nil {
		return os.WriteFile(termination, []byte(NoneKept), 0o644)
	}
	for _, ref := range refs {
		repo, digest, folder, err := splitDigest(ref)
		if err != nil {
			return err
		}
		if err := push(ctx, r, filepath.Join(dir, folder), repo+":kept-"+folder[:12]); err != nil {
			return fmt.Errorf("%s: %w", ref, err)
		}
		if _, err := r.ManifestBody(ctx, repo, digest); err != nil {
			return fmt.Errorf("%s is not the image that was kept: %w", ref, err)
		}
	}
	return nil
}
