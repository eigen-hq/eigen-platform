package cell

import (
	"context"
	"encoding/json"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// readState is what a part of the platform tells the others, JSON under a key
// of a ConfigMap; none is what it gives before the part wrote anything.
func readState[T any](ctx context.Context, c client.Reader, name, key string, none T) (T, error) {
	var cm corev1.ConfigMap
	if err := c.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: name}, &cm); err != nil {
		return none, client.IgnoreNotFound(err)
	}
	st := none
	if raw := cm.Data[key]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &st); err != nil {
			return st, fmt.Errorf("ConfigMap %s: %w", name, err)
		}
	}
	return st, nil
}
