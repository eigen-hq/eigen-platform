package cell

import (
	"context"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/inwords"
)

// Stamp is the one form in which text the backend writes names a moment
// (E-426): UTC, to the minute. Where people read the text, inwords.LocalTimes and
// the console turn it into their time.
const Stamp = inwords.Stamp

// Zone is the cell's time zone, where the company is (E-416); UTC while
// nobody set one.
func Zone(ctx context.Context, c client.Reader) (*time.Location, error) {
	w, err := ReadUpdateWindow(ctx, c)
	if err != nil {
		return nil, err
	}
	return w.Location(), nil
}
