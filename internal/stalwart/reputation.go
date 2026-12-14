package stalwart

import (
	"context"
	"strings"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The reputation lists an admin switched on (E-553) are DNS lists of the
// server's own, named repPrefix: Stalwart's provider objects stay off
// (E-549), and every list is asked the same way, by its zone.
const repPrefix = "CELL_REP_"

// The tags a listing gives and what they add to a mail's spam score (spam
// from 5): a listed sender's address alone does not make a mail spam, a
// listed domain in it almost does, as Stalwart scores Spamhaus's.
var repTags = map[string]float64{"CELL_REPUTATION_ADDRESS": 4.0, "CELL_REPUTATION_DOMAIN": 4.5}

// repTagRule is cell.ReputationListed as the server's expression: a 127.x
// answer lists, but for the refusals.
const repTagRule = "octets[0] != 127 || octets[1] == 255 || (octets[1] == 0 && octets[2] == 0 && octets[3] == 1) || (octets[1] == 0 && octets[2] == 1 && octets[3] == 255)"

// SetReputation has the next Setup ask lists, with key for those that take
// one.
func (c *Client) SetReputation(lists []cell.ReputationList, key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.reputation, c.repKey = lists, key
}

// repObjects are the server's DNS lists for the lists, by name. An address
// list is asked for the address that connects, never addresses in
// headers, which name the sender's own provider and home.
func (c *Client) repObjects() map[string]map[string]any {
	c.mu.Lock()
	lists, key := c.reputation, c.repKey
	c.mu.Unlock()
	out := map[string]map[string]any{}
	for _, l := range lists {
		if l.Keyed && key == "" {
			continue
		}
		suffix := "'" + l.QueryName("", key) + "'"
		typ, tag := "Ip", "'CELL_REPUTATION_ADDRESS'"
		zone := map[string]any{"match": map[string]any{"0": map[string]any{"if": "location == 'tcp'", "then": "ip_reverse + " + suffix}}, "else": "false"}
		if l.Domains {
			typ, tag = "Domain", "'CELL_REPUTATION_DOMAIN'"
			zone = map[string]any{"match": map[string]any{}, "else": "value + " + suffix}
		}
		name := repPrefix + strings.ToUpper(typ+"_"+strings.NewReplacer(".", "_", "-", "_").Replace(l.Zone))
		out[name] = map[string]any{"@type": typ, "name": name, "enable": true, "zone": zone,
			"tag": map[string]any{"match": map[string]any{"0": map[string]any{"if": repTagRule, "then": "false"}}, "else": tag}}
	}
	return out
}

// ensureReputation keeps the server's lists as SetReputation says, and the
// tags they give. objs are the server's DNS lists.
func (c *Client) ensureReputation(ctx context.Context, objs []map[string]any) (bool, error) {
	changed := false
	var tags []struct{ ID, Tag string }
	if err := c.list(ctx, "SpamTag", map[string]any{"properties": []string{"tag"}}, &tags); err != nil {
		return changed, err
	}
	for t, score := range repTags {
		found := false
		for _, x := range tags {
			found = found || x.Tag == t
		}
		if !found {
			if _, err := c.create(ctx, "SpamTag", map[string]any{"@type": "Score", "tag": t, "score": score}); err != nil {
				return changed, err
			}
			changed = true
		}
	}
	want := c.repObjects()
	update, destroy := map[string]any{}, []string{}
	for _, o := range objs {
		name, _ := o["name"].(string)
		id, _ := o["id"].(string)
		if !strings.HasPrefix(name, repPrefix) {
			continue
		}
		w, ok := want[name]
		switch {
		case !ok:
			destroy = append(destroy, id)
		case !sameJSON(o["zone"], w["zone"]) || !sameJSON(o["tag"], w["tag"]) || o["enable"] != true:
			update[id] = map[string]any{"zone": w["zone"], "tag": w["tag"], "enable": true}
		}
		delete(want, name)
	}
	args := map[string]any{}
	if len(update) > 0 {
		args["update"] = update
	}
	if len(destroy) > 0 {
		args["destroy"] = destroy
	}
	if len(want) > 0 {
		create := map[string]any{}
		for name, w := range want {
			create[name] = w
		}
		args["create"] = create
	}
	if len(args) == 0 {
		return changed, nil
	}
	_, err := c.set(ctx, "SpamDnsblServer", args)
	return true, err
}
