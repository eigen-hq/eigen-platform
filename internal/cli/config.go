package cli

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/zalando/go-keyring"
)

// config is what the command remembers: which companies somebody is signed in
// to and which one counts. It holds no secret.
type config struct {
	Current   string              `json:"current,omitempty"`
	Companies map[string]*company `json:"companies,omitempty"`
	path      string
}

// company is one cell, by its domain.
type company struct {
	// API is where its API answers, Token where a sign-in is renewed and
	// Client who asks there.
	API    string `json:"api"`
	Token  string `json:"token"`
	Client string `json:"client"`
	Name   string `json:"name,omitempty"`
	User   string `json:"user"`
	// Machine: an account for programs, which signs in with its app password.
	Machine bool `json:"machine,omitempty"`
}

func configDir() string {
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return filepath.Join(d, Name)
	}
	if runtime.GOOS == "windows" {
		if d, err := os.UserConfigDir(); err == nil {
			return filepath.Join(d, Name)
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", Name)
}

func loadConfig() (*config, error) {
	c := &config{path: filepath.Join(configDir(), "config.json"), Companies: map[string]*company{}}
	b, err := os.ReadFile(c.path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err == nil {
		err = json.Unmarshal(b, c)
	}
	if err != nil {
		return nil, &failure{Title: say("The settings of this command cannot be read"), Detail: c.path, Raw: err.Error(), Next: []step{{Text: say("Delete the file and sign in again:"), Command: Name + " login"}}}
	}
	return c, nil
}

func (c *config) save() error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return writePrivate(c.path, append(b, '\n'))
}

// writePrivate puts a file in place whole, for this person's eyes only.
func writePrivate(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".new-*")
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	err = errors.Join(err, f.Close())
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

func (c *config) domains() []string {
	var out []string
	for d := range c.Companies {
		out = append(out, d)
	}
	slices.Sort(out)
	return out
}

// find takes a company by its domain or the first word of it.
func (c *config) find(what string) (string, bool) {
	if _, ok := c.Companies[what]; ok {
		return what, true
	}
	if _, d, err := apiOf(what); err == nil && c.Companies[d] != nil {
		return d, true // as it stands in the browser
	}
	var near []string
	for _, d := range c.domains() {
		if strings.HasPrefix(d, what+".") || strings.EqualFold(c.Companies[d].Name, what) {
			near = append(near, d)
		}
	}
	if len(near) == 1 {
		return near[0], true
	}
	return "", false
}

// vault keeps what a sign-in lives from.
type vault interface {
	get(domain string) (string, error)
	set(domain, secret string) error
	drop(domain string) error
}

// systemVault is the system's own: the keychain of macOS, the credential
// manager of Windows, the secret service of a Linux desktop. A server has
// none: there it is a file only this person reads.
type systemVault struct{}

func (systemVault) file(domain string) string {
	return filepath.Join(configDir(), "secrets", strings.NewReplacer("/", "_", ":", "_", "\\", "_").Replace(domain))
}

func (v systemVault) get(domain string) (string, error) {
	if b, err := os.ReadFile(v.file(domain)); err == nil {
		return string(b), nil
	}
	return keyring.Get(Name, domain)
}

func (v systemVault) set(domain, secret string) error {
	if keyring.Set(Name, domain, secret) == nil {
		_ = os.Remove(v.file(domain))
		return nil
	}
	return writePrivate(v.file(domain), []byte(secret))
}

func (v systemVault) drop(domain string) error {
	_ = keyring.Delete(Name, domain)
	if err := os.Remove(v.file(domain)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
