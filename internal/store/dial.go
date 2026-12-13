package store

import (
	"net"
	"time"
)

// dialer reaches the database. A machine that dies sends no reset, so a
// connection to the primary on it would hang until the kernel gives up,
// minutes later: keepalives and, on Linux, a bound on unanswered data end
// it within half a minute, and the pool connects again, to the new primary
// once the database operator promoted the standby (E-537).
var dialer = &net.Dialer{
	Timeout:         5 * time.Second,
	KeepAliveConfig: net.KeepAliveConfig{Enable: true, Idle: 10 * time.Second, Interval: 5 * time.Second, Count: 3},
	Control:         userTimeout,
}
