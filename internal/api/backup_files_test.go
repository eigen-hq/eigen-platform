package api

import (
	"strings"
	"testing"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// What can come back: removed and changed files of the recorded volumes,
// where the app sees them; directories, added files, the snapshot's own
// folders and other volumes stay out (E-570).
func TestReadDiff(t *testing.T) {
	log := `{"message_type":"change","path":"/data/data/docs/Offer [final].docx","modifier":"M"}
{"message_type":"change","path":"/data/data/scans/","modifier":"-"}
{"message_type":"change","path":"/data/data/scans/Invoice.pdf","modifier":"-"}
{"message_type":"change","path":"/data/data/new.txt","modifier":"+"}
{"message_type":"change","path":"/data/data/meta.txt","modifier":"U"}
{"message_type":"change","path":"/data/.cell/app.yaml","modifier":"M"}
{"message_type":"change","path":"/data/other/x","modifier":"M"}
{"message_type":"change","path":"/data/cache/thumb.png","modifier":"MU"}
not json`
	mount := func(v string) string {
		if v == "data" {
			return "/var/lib/app"
		}
		return ""
	}
	files, cut, whole, err := readDiff(strings.NewReader(log+"\n"+cellv1.ChangesEnd+"\n"), []string{"data", "cache"}, mount)
	if err != nil || cut || !whole {
		t.Fatal(err, cut, whole)
	}
	// What a machine says that lost the log, and a list that broke off: neither says that nothing else changed.
	for _, lost := range []string{"unable to retrieve container logs for containerd://4f1", log} {
		if _, _, whole, _ := readDiff(strings.NewReader(lost), []string{"data"}, mount); whole {
			t.Errorf("read as a whole list: %s", lost)
		}
	}
	want := []changedFile{
		{Path: "data/docs/Offer [final].docx", Shown: "/var/lib/app/docs/Offer [final].docx", Change: "changed"},
		{Path: "data/scans/Invoice.pdf", Shown: "/var/lib/app/scans/Invoice.pdf", Change: "deleted"},
		{Path: "cache/thumb.png", Shown: "cache/thumb.png", Change: "changed"},
	}
	if len(files) != len(want) {
		t.Fatalf("got %+v", files)
	}
	for i := range want {
		if files[i] != want[i] {
			t.Errorf("file %d: got %+v, want %+v", i, files[i], want[i])
		}
	}
	b := &cellv1.Backup{}
	b.Name, b.Status.Claims = "b", []string{"data"}
	for p, ok := range map[string]bool{"data/docs/a.txt": true, "data/../etc/x": false, "data/./a": false, "/data/a": false, "data": false, "other/a": false, "data/docs/": true, "data/": false, "data/docs//": false, "data/docs/../": false, "data/.cell-restore-x/a": false} {
		if err := filePath(b, p); (err == nil) != ok {
			t.Errorf("filePath(%q): %v", p, err)
		}
	}
}
