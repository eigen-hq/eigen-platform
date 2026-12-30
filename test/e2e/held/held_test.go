package held

import "testing"

func TestWhy(t *testing.T) {
	for _, c := range []struct {
		domain, test string
		may          bool
	}{
		{"cell.test", "TestBackupAndRestore", true},
		{"cell.localhost", "TestPeople", true},
		{"mueller-bau.cell.example", "TestMCPGateway", true},
		{"company.com", "TestBackupAndRestore", false},
		{"company.com", "TestBackupAndRestore/forgejo", false},
		{"test.company.com", "TestPeople", false}, // a name that only sounds like a test
		{"cell.lan", "TestPeople", false},
		{"", "TestPeople", false},
		{"company.com", "TestGuideAnswers", true},
		{"company.com", "TestGuideAnswersMore", false},
	} {
		if why := Why(c.domain, c.test); (why == "") != c.may {
			t.Errorf("%s on %q: %q, may run: %t", c.test, c.domain, why, c.may)
		}
	}
}
