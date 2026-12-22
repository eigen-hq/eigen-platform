//go:build !linux

package device

// Here is nil on a system that cannot join yet: it joins by implementing
// System.
func Here() System { return nil }
