package oci

import (
	"archive/tar"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Export writes the image reference s names for linux on arch (or, without
// one, its first for linux) to w as docker save does, so a scanner reads it
// without a container runtime (E-463). It fails for an image of more than
// max bytes. Nothing of the image runs.
func (r *Resolver) Export(ctx context.Context, s, arch string, w io.Writer, max int64) error {
	c, err := r.open(s)
	if err != nil {
		return err
	}
	want := c.ref.digest
	if want == "" {
		want = c.ref.tag
	}
	body, media, digest, err := c.manifest(ctx, want)
	if err != nil {
		return err
	}
	if c.ref.digest != "" && digest != c.ref.digest {
		return fmt.Errorf("%w: the registry sent %s for %s", ErrPermanent, digest, c.ref.digest)
	}
	if media == mediaIndex || media == mediaList {
		var idx struct {
			Manifests []struct {
				Digest   string `json:"digest"`
				Platform struct {
					OS           string `json:"os"`
					Architecture string `json:"architecture"`
				} `json:"platform"`
			} `json:"manifests"`
		}
		if err := json.Unmarshal(body, &idx); err != nil {
			return fmt.Errorf("%w: index: %v", ErrPermanent, err)
		}
		child := ""
		for _, m := range idx.Manifests {
			if m.Platform.OS == "linux" && ValidDigest(m.Digest) && (child == "" || m.Platform.Architecture == arch) {
				child = m.Digest
				if m.Platform.Architecture == arch {
					break
				}
			}
		}
		if child == "" {
			return fmt.Errorf("%w: %s has no image for linux", ErrPermanent, s)
		}
		if body, _, digest, err = c.manifest(ctx, child); err != nil {
			return err
		}
		if digest != child {
			return fmt.Errorf("%w: the registry sent %s for %s", ErrPermanent, digest, child)
		}
	}
	var m Manifest
	if err := json.Unmarshal(body, &m); err != nil || m.Config == nil || !ValidDigest(m.Config.Digest) {
		return fmt.Errorf("%w: manifest without a config", ErrPermanent)
	}
	left := max
	for _, l := range append([]Descriptor{*m.Config}, m.Layers...) {
		if !ValidDigest(l.Digest) || l.Size < 0 {
			return fmt.Errorf("%w: layer %q", ErrPermanent, l.Digest)
		}
		// Subtracted: the sizes are the registry's word, and a sum may overflow.
		if l.Size > left {
			return fmt.Errorf("%w: it holds more than the %d MiB the check reads", ErrPermanent, max>>20)
		}
		left -= l.Size
	}
	tw := tar.NewWriter(w)
	name := func(d, ext string) string { return strings.TrimPrefix(d, "sha256:") + ext }
	list := []struct {
		Config   string
		RepoTags []string
		Layers   []string
	}{{Config: name(m.Config.Digest, ".json")}}
	seen := map[string]bool{}
	for _, l := range m.Layers {
		list[0].Layers = append(list[0].Layers, name(l.Digest, ".tar.gz"))
	}
	top, err := json.Marshal(list)
	if err != nil {
		return err
	}
	if err := tw.WriteHeader(&tar.Header{Name: "manifest.json", Mode: 0o644, Size: int64(len(top))}); err != nil {
		return err
	}
	if _, err := tw.Write(top); err != nil {
		return err
	}
	if err := c.blob(ctx, tw, *m.Config, name(m.Config.Digest, ".json")); err != nil {
		return err
	}
	for _, l := range m.Layers {
		if seen[l.Digest] {
			continue
		}
		seen[l.Digest] = true
		if err := c.blob(ctx, tw, l, name(l.Digest, ".tar.gz")); err != nil {
			return err
		}
	}
	return tw.Close()
}

// blob streams blob d into tw as file name and checks its digest.
func (c *session) blob(ctx context.Context, tw *tar.Writer, d Descriptor, name string) error {
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: d.Size}); err != nil {
		return err
	}
	return c.stream(ctx, tw, d)
}

// Layer writes the one layer of type media of the artifact reference s
// names to w, such as the vulnerability database (E-606). It fails for a
// layer of more than max bytes.
func (r *Resolver) Layer(ctx context.Context, s, media string, w io.Writer, max int64) error {
	c, err := r.open(s)
	if err != nil {
		return err
	}
	want := c.ref.digest
	if want == "" {
		want = c.ref.tag
	}
	body, _, digest, err := c.manifest(ctx, want)
	if err != nil {
		return err
	}
	if c.ref.digest != "" && digest != c.ref.digest {
		return fmt.Errorf("%w: the registry sent %s for %s", ErrPermanent, digest, c.ref.digest)
	}
	var m Manifest
	if err := json.Unmarshal(body, &m); err != nil {
		return fmt.Errorf("%w: manifest: %v", ErrPermanent, err)
	}
	for _, l := range m.Layers {
		if l.MediaType != media {
			continue
		}
		if !ValidDigest(l.Digest) || l.Size < 0 || l.Size > max {
			return fmt.Errorf("%w: layer %s of %d bytes, at most %d", ErrPermanent, l.Digest, l.Size, max)
		}
		return c.stream(ctx, w, l)
	}
	return fmt.Errorf("%w: %s has no layer of type %s", ErrPermanent, s, media)
}

// stream copies blob d to w and checks its digest. The session has its pull
// token from the manifest already; a token that ran out during a long
// download (Docker Hub's last 5 minutes) is taken anew.
func (c *session) stream(ctx context.Context, w io.Writer, d Descriptor) error {
	// A layer may take longer than an answer may: ctx bounds it.
	long := *c.client
	long.Timeout = 0
	var res *http.Response
	for try := 0; ; try++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/v2/"+c.ref.repo+"/blobs/"+d.Digest, nil)
		if err != nil {
			return err
		}
		if c.token != "" {
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
		if res, err = do(&long, req); err != nil {
			return err
		}
		if res.StatusCode != http.StatusUnauthorized || try > 0 {
			break
		}
		_ = res.Body.Close()
		if err := c.login(ctx, res.Header.Get("WWW-Authenticate")); err != nil {
			return err
		}
	}
	defer func() { _ = res.Body.Close() }()
	if err := status(res, http.StatusOK, "blob "+d.Digest); err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, h), io.LimitReader(res.Body, d.Size))
	if err != nil {
		return err
	}
	if n != d.Size || "sha256:"+hex.EncodeToString(h.Sum(nil)) != d.Digest {
		return fmt.Errorf("%w: blob %s does not match its digest", ErrPermanent, d.Digest)
	}
	return nil
}
