// Package webpush tells a person's phone or browser something while no page
// is open: through the push service of whoever made the browser (RFC 8030),
// encrypted for that browser alone (RFC 8291) and signed by the cell
// (RFC 8292). The service carries what it cannot read.
package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// MaxText is how much one message holds: what every service must take
// (RFC 8030, 7.2), less what the encryption adds.
const MaxText = recordSize - 86 - 1 - 16

// recordSize is the one record a message is made of (RFC 8291, 4).
const recordSize = 4096

// ErrGone is a browser that takes no messages any more: the person took the
// right back, or it is another browser by now.
var ErrGone = errors.New("this browser takes no messages any more")

var b64 = base64.RawURLEncoding

// Key is what the cell signs with. A browser connects to one key and takes
// messages of no other.
type Key struct{ private *ecdsa.PrivateKey }

// NewKey makes a key.
func NewKey() (*Key, error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return &Key{k}, nil
}

// ReadKey reads what Bytes wrote.
func ReadKey(raw []byte) (*Key, error) {
	k, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return nil, fmt.Errorf("the key the cell signs its messages with: %w", err)
	}
	return &Key{k}, nil
}

// Bytes is the key as it is kept.
func (k *Key) Bytes() ([]byte, error) { return k.private.Bytes() }

// Public is what a browser connects to: applicationServerKey of the Push API.
func (k *Key) Public() (string, error) {
	raw, err := k.private.PublicKey.Bytes()
	return b64.EncodeToString(raw), err
}

// Browser is where a message goes: a PushSubscription of the Push API.
type Browser struct {
	// Endpoint is the address at the push service. Who knows it can send
	// there, so it is kept like a password.
	Endpoint string
	// Key and Auth are the browser's, for which the message is encrypted.
	Key, Auth string
}

// Check refuses what no browser hands out.
func (b Browser) Check() error {
	u, err := url.Parse(b.Endpoint)
	switch {
	case err != nil:
		return err
	case u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" || len(b.Endpoint) > 2000:
		return errors.New("the address at the push service is not a plain https address")
	}
	_, _, err = b.keys()
	return err
}

func (b Browser) keys() (*ecdh.PublicKey, []byte, error) {
	raw, err := decode(b.Key)
	if err != nil {
		return nil, nil, fmt.Errorf("the browser's key: %w", err)
	}
	key, err := ecdh.P256().NewPublicKey(raw)
	if err != nil {
		return nil, nil, fmt.Errorf("the browser's key: %w", err)
	}
	auth, err := decode(b.Auth)
	if err == nil && len(auth) != 16 {
		err = errors.New("it is not 16 bytes long")
	}
	if err != nil {
		return nil, nil, fmt.Errorf("the browser's secret: %w", err)
	}
	return key, auth, nil
}

func decode(s string) ([]byte, error) { return b64.DecodeString(strings.TrimRight(s, "=")) }

// Message is what one browser gets.
type Message struct {
	Text []byte
	// Keep is how long the service holds it for a phone that is off.
	Keep time.Duration
	// Urgent wakes a phone that saves its battery.
	Urgent bool
	// Topic replaces an earlier message of the same topic that did not
	// arrive yet: at most 32 letters, digits, - and _.
	Topic string
}

// Send hands m to the service of b. from is an address where the cell is
// reached, which the service may ask for when something is wrong.
func (k *Key) Send(ctx context.Context, by *http.Client, b Browser, m Message, from string, now time.Time) error {
	body, err := seal(b, m.Text)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	signed, err := k.sign(req.URL, from, now)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", signed)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", strconv.Itoa(int(m.Keep/time.Second)))
	req.Header.Set("Urgency", "normal")
	if m.Urgent {
		req.Header.Set("Urgency", "high")
	}
	if m.Topic != "" {
		req.Header.Set("Topic", m.Topic)
	}
	res, err := by.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	said, _ := io.ReadAll(io.LimitReader(res.Body, 300))
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		return ErrGone
	case res.StatusCode/100 != 2:
		return fmt.Errorf("the push service %s answered %s: %s", req.URL.Host, res.Status, said)
	}
	return nil
}

// sign says who sends to the service at u, for the next hours (RFC 8292).
func (k *Key) sign(u *url.URL, from string, now time.Time) (string, error) {
	claims, err := json.Marshal(map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": now.Add(12 * time.Hour).Unix(), "sub": from})
	if err != nil {
		return "", err
	}
	token := b64.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + b64.EncodeToString(claims)
	sum := sha256.Sum256([]byte(token))
	r, s, err := ecdsa.Sign(rand.Reader, k.private, sum[:])
	if err != nil {
		return "", err
	}
	var sig [64]byte
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	public, err := k.Public()
	return "vapid t=" + token + "." + b64.EncodeToString(sig[:]) + ", k=" + public, err
}

// seal encrypts text for b with a key that is used once.
func seal(b Browser, text []byte) ([]byte, error) {
	once, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	var salt [16]byte
	if _, err := rand.Read(salt[:]); err != nil {
		return nil, err
	}
	return sealWith(b, text, once, salt[:])
}

func sealWith(b Browser, text []byte, once *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	if len(text) > MaxText {
		return nil, fmt.Errorf("a message holds %d bytes, this one has %d", MaxText, len(text))
	}
	theirs, auth, err := b.keys()
	if err != nil {
		return nil, err
	}
	secret, err := once.ECDH(theirs)
	if err != nil {
		return nil, err
	}
	ours := once.PublicKey().Bytes()
	both, err := hkdf.Key(sha256.New, secret, auth, "WebPush: info\x00"+string(theirs.Bytes())+string(ours), 32)
	if err != nil {
		return nil, err
	}
	key, err := hkdf.Key(sha256.New, both, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, both, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	out := binary.BigEndian.AppendUint32(bytes.Clone(salt), recordSize)
	out = append(append(out, byte(len(ours))), ours...)
	// 2 ends the last record (RFC 8188).
	return gcm.Seal(out, nonce, append(bytes.Clone(text), 2), nil), nil
}
