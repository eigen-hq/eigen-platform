package cell

import (
	"compress/gzip"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io"
	"strings"

	"golang.org/x/crypto/scrypt"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// An export is plain files, but a person's assistant holds what they said to
// it alone. Its part is sealed (E-1669): encrypted with a key that follows
// from the backup key of the cell it came from, as its backups are. The new
// cell is told that backup key once and keeps only what follows from it, which
// opens this one export and no backup.

// Where a new cell keeps the key to the sealed parts of the export it brings
// in: SealKeyKey for the folder SealFolderKey names. SealGivenKey is the old
// cell's backup key as the installer was given it, until the move begins.
const (
	SealSecret    = "cell-move-in-key"
	SealKeyKey    = "key"
	SealFolderKey = "folder"
	SealGivenKey  = "given"
)

// Seal is the key to the sealed parts of one export.
type Seal []byte

// NewSeal is the key to the sealed parts of the export in folder of the cell
// with backupKey. It takes a moment, so nobody guesses a backup key by the
// Mark an export carries.
func NewSeal(backupKey, folder string) (Seal, error) {
	return scrypt.Key([]byte(backupKey), []byte("cell-export/"+folder), 1<<15, 8, 1, 32)
}

func (s Seal) of(what string) string {
	mac := hmac.New(sha256.New, s)
	_, _ = mac.Write([]byte(what))
	return hex.EncodeToString(mac.Sum(nil))
}

// Mark stands in the export beside each sealed part: it tells the right key
// from a wrong one before anything is read.
func (s Seal) Mark() string { return s.of("mark")[:16] }

// Password seals app's part. Its person is in it: the part does not open for
// an app of the same name that says it is somebody else's.
func (s Seal) Password(app *cellv1.App) string {
	return s.of("app\x00" + app.Name + "\x00" + app.Spec.Owner)
}

// BackupKeyIn is the backup key in what somebody copied off an emergency sheet:
// the key itself, or the recovery code, which holds it.
func BackupKeyIn(said string) string {
	said = strings.TrimSpace(said)
	packed, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(strings.Join(strings.Fields(said), ""), "="))
	if err != nil {
		return said
	}
	z, err := gzip.NewReader(strings.NewReader(string(packed)))
	if err != nil {
		return said
	}
	lines, err := io.ReadAll(io.LimitReader(z, 1<<20))
	if err != nil {
		return said
	}
	for l := range strings.Lines(string(lines)) {
		if key, ok := strings.CutPrefix(strings.TrimSuffix(l, "\n"), "CELL_BACKUP_PASSWORD="); ok {
			return key
		}
	}
	return said
}
