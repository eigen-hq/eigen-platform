package cell

import "testing"

func TestOutsideName(t *testing.T) {
	for line, want := range map[string]string{
		`Error: getaddrinfo ENOTFOUND api.weather.com`:                                                                    "api.weather.com",
		`dial tcp: lookup api.github.com on 10.43.0.53:53: no such host`:                                                  "api.github.com",
		`curl: (6) Could not resolve host: example.org`:                                                                   "example.org",
		`HTTPSConnectionPool(host='api.openai.com', port=443): Max retries exceeded (Caused by NameResolutionError("x"))`: "api.openai.com",
		`PHP Warning: php_network_getaddresses: getaddrinfo for api.stripe.com failed: Name or service not known`:         "api.stripe.com",
		`java.net.UnknownHostException: repo.maven.org`:                                                                   "repo.maven.org",
		`Failed to resolve 'fonts.googleapis.com' ([Errno -2] Name or service not known)`:                                 "fonts.googleapis.com",
		`getaddrinfo ENOTFOUND notes-db.app-notes.svc.cluster.local`:                                                      "",
		`getaddrinfo ENOTFOUND postgres`:                                                                                  "",
		`listening on 0.0.0.0:3000`:                                                                                       "",
		`GET https://api.weather.com 200`:                                                                                 "",
	} {
		if got := OutsideName(line); got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
}
