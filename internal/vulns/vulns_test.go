package vulns

import (
	"testing"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Trivy's report becomes the short form: kernel packages left out, an odd
// severity unknown, and finds of two images joined by vulnerability, the
// most serious and fixable first.
func TestFromTrivyGroupCount(t *testing.T) {
	raw := []byte(`{"Metadata":{"OS":{"Family":"debian","Name":"13.8"}},"Results":[
	 {"Type":"debian","Vulnerabilities":[
	  {"VulnerabilityID":"CVE-1","PkgName":"apache2","InstalledVersion":"2.4.1","FixedVersion":"2.4.2","Severity":"HIGH","Title":"  a   hole "},
	  {"VulnerabilityID":"CVE-2","PkgName":"linux-libc-dev","InstalledVersion":"6.1","Severity":"CRITICAL"},
	  {"VulnerabilityID":"CVE-3","PkgName":"zlib1g","InstalledVersion":"1.3","Severity":"NEGLIGIBLE"}]},
	 {"Type":"gobinary","Vulnerabilities":[
	  {"VulnerabilityID":"CVE-4","PkgName":"stdlib","InstalledVersion":"1.24.0","Severity":"CRITICAL"}]}]}`)
	r, err := FromTrivy(raw)
	if err != nil {
		t.Fatal(err)
	}
	if r.OS != "debian 13.8" || len(r.Found) != 3 || r.Found[0].Title != "a hole" || r.Found[1].Severity != "unknown" || r.Found[2].Kind != "gobinary" {
		t.Fatalf("%+v", r)
	}
	other := Report{Found: []Find{{ID: "CVE-1", Severity: "critical", Package: "apache2", Installed: "2.4.0"}}}
	vs := Group(map[string]Report{"a": r, "b": other})
	if len(vs) != 3 || vs[0].ID != "CVE-1" || vs[0].Severity != "critical" || !vs[0].Fixable || len(vs[0].Packages) != 2 || vs[1].ID != "CVE-4" {
		t.Fatalf("%+v", vs)
	}
	all, fixable := Count(vs)
	if all != (cellv1.VulnCounts{Critical: 2, Unknown: 1}) || fixable != (cellv1.VulnCounts{Critical: 1}) {
		t.Fatalf("all %+v, fixable %+v", all, fixable)
	}
	if _, err := FromTrivy([]byte("not json")); err == nil {
		t.Fatal("a broken report reads")
	}
}
