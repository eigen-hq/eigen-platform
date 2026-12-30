package cell

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// What seals an assistant's part follows from the cell's backup key, the
// export and whose it is: change one, and it does not open.
func TestSeal(t *testing.T) {
	app := func(name, owner string) *cellv1.App {
		return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.AppSpec{Owner: owner}}
	}
	seal := func(key, folder string) Seal {
		s, err := NewSeal(key, folder)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a := seal("k", "one")
	if !bytes.Equal(a, seal("k", "one")) || a.Mark() == seal("k", "two").Mark() || a.Mark() == seal("l", "one").Mark() {
		t.Error("the key does not follow from the backup key and the export")
	}
	mine := a.Password(app("assistant-ada", "ada"))
	if mine == a.Password(app("assistant-ada", "eve")) || mine == a.Password(app("assistant-eve", "ada")) || mine == a.Mark() {
		t.Error("it opens for somebody else")
	}
}

func TestBackupKeyIn(t *testing.T) {
	var z bytes.Buffer
	w := gzip.NewWriter(&z)
	_, _ = w.Write([]byte("CELL_DOMAIN=example.org\nCELL_BACKUP_PASSWORD=k3y=\nCELL_X=1\n"))
	_ = w.Close()
	code := base64.RawURLEncoding.EncodeToString(z.Bytes())
	for said, want := range map[string]string{" k3y=\n": "k3y=", code: "k3y=", code[:20] + "\n" + code[20:]: "k3y=", "abcd": "abcd"} {
		if got := BackupKeyIn(said); got != want {
			t.Errorf("%q: %q, want %q", said, got, want)
		}
	}
}
