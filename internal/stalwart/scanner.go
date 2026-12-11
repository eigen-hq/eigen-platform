package stalwart

import (
	"context"
	"net"
	"strconv"
)

// scannerRule: every mail but the cell's own notices, which the cell writes
// itself.
const scannerRule = "listener != 'internal'"

// SetScanner has the next Setup send every mail through the milter at addr
// (host:port) before it is taken (E-470): the cell's malware scanner.
// Empty leaves the server as it is.
func (c *Client) SetScanner(addr string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.scanner = addr
}

// ensureScanner keeps the milter as SetScanner says. While it does not
// answer, the server takes no mail and the sending side tries again.
func (c *Client) ensureScanner(ctx context.Context) error {
	c.mu.Lock()
	addr := c.scanner
	c.mu.Unlock()
	if addr == "" {
		return nil
	}
	host, p, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	port, err := strconv.Atoi(p)
	if err != nil {
		return err
	}
	want := map[string]any{"host": host, "port": port, "useTls": false, "tempFailOnError": true, "protocolVersion": "v6",
		"stages": map[string]bool{"data": true},
		"enable": map[string]any{"match": map[string]any{"0": map[string]any{"if": scannerRule, "then": "true"}}, "else": "false"},
		// A large archive right after new signatures came takes its time.
		"dataTimeout": 240000}
	var milters []map[string]any
	if err := c.list(ctx, "MtaMilter", nil, &milters); err != nil {
		return err
	}
	if len(milters) == 0 {
		_, err := c.create(ctx, "MtaMilter", want)
		c.settled = c.settled && err != nil
		return err
	}
	// The server has no other: nobody but Setup writes its settings.
	for k, v := range want {
		if !sameJSON(milters[0][k], v) {
			id, _ := milters[0]["id"].(string)
			c.settled = false
			_, err := c.set(ctx, "MtaMilter", map[string]any{"update": map[string]any{id: want}})
			return err
		}
	}
	return nil
}
