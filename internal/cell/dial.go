package cell

import (
	"net"
	"net/http"
	"time"
)

// DialFor is how long a connection to a service of the cell may take to
// open. A Service without a pod that is ready drops the packets instead of
// refusing the connection, so without a limit of its own a call to one that is
// stopped or starting waits as long as the whole call may take (E-797).
const DialFor = 5 * time.Second

// Dialer opens connections to the cell's services.
func Dialer() *net.Dialer { return &net.Dialer{Timeout: DialFor, KeepAlive: 30 * time.Second} }

// InsideHTTP calls the cell's services, each call within timeout.
func InsideHTTP(timeout time.Duration) *http.Client { return httpClient(timeout, Dialer()) }

func httpClient(timeout time.Duration, d *net.Dialer) *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = d.DialContext
	return &http.Client{Timeout: timeout, Transport: t}
}
