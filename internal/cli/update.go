package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"

	"github.com/spf13/cobra"
)

// updateCmd takes the command the company's own platform hands out: it fits
// that platform, and no other server is asked.
func (a *app) updateCmd() *cobra.Command {
	return ops(&cobra.Command{Use: "update", Short: say("Bring this command up to date"), Args: takes(0), RunE: func(cmd *cobra.Command, _ []string) error {
		ctx := cmd.Context()
		c, err := a.connect(ctx)
		if err != nil {
			return err
		}
		self, err := os.Executable()
		if err == nil {
			self, err = filepath.EvalSymlinks(self)
		}
		if err != nil {
			return err
		}
		old, err := os.ReadFile(self)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(old)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+at("/v0/cli/{os}/{arch}", runtime.GOOS, runtime.GOARCH), nil)
		if err != nil {
			return err
		}
		req.Header.Set("If-None-Match", `"`+hex.EncodeToString(sum[:])+`"`)
		req.Header.Set("Accept-Language", language)
		d := a.doing(say("Looking for a new one"))
		defer d.end()
		resp, err := c.http.Do(req)
		if err != nil {
			return c.unreachable(err)
		}
		if resp.StatusCode >= 400 {
			return refusal(resp)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode == http.StatusNotModified {
			d.end()
			return a.own(map[string]bool{"updated": false}, func() error { a.done(say("It is up to date")); return nil })
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, 100<<20))
		if err != nil {
			return c.unreachable(err)
		}
		// Half a file never takes the place of a whole one.
		if got := sha256.Sum256(b); resp.Header.Get("ETag") != `"`+hex.EncodeToString(got[:])+`"` {
			return &failure{Title: say("The download did not come through whole"), Detail: say("Nothing was changed. Try again.")}
		}
		if err := swap(self, b); err != nil {
			if errors.Is(err, fs.ErrPermission) {
				return &failure{Title: say("This command may not replace itself"), Detail: say("It lies in a folder of the system: %s", self), Next: []step{{Command: "sudo " + Name + " update"}}}
			}
			return err
		}
		d.end()
		return a.own(map[string]bool{"updated": true}, func() error { a.done(say("Up to date now")); return nil })
	}}, "getCommand")
}

func swap(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+Name+"-*")
	if err != nil {
		return err
	}
	_, err = io.Copy(f, bytes.NewReader(b))
	err = errors.Join(err, f.Chmod(0o755), f.Close())
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}
