package store

import (
	"context"
	"time"
)

// Lock holds name across every API process (E-537): a session advisory
// lock in the platform database, held on a connection of its own until
// unlock. Waiting holds no connection, so waiters never starve the queries
// of the one that holds it. A lock whose connection breaks (a failover)
// ends with it.
// ponytail: polls every 50 ms while another holds it; a blocking lock on
// a pool of its own if locks ever queue.
func (d *DB) Lock(ctx context.Context, name string) (func(), error) {
	for {
		unlock, ok, err := d.TryLock(ctx, name)
		if err != nil || ok {
			return unlock, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// TryLock holds name if no process holds it, else answers false at once.
func (d *DB) TryLock(ctx context.Context, name string) (func(), bool, error) {
	conn, err := d.pool.Acquire(ctx)
	if err != nil {
		return nil, false, err
	}
	var ok bool
	if err := conn.QueryRow(ctx, "select pg_try_advisory_lock(10, hashtext($1))", name).Scan(&ok); err != nil || !ok {
		conn.Release()
		return nil, false, err
	}
	return func() {
		// Its own time: the caller's context may be over.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := conn.Exec(ctx, "select pg_advisory_unlock(10, hashtext($1))", name); err != nil {
			// Closed, so the pool drops it instead of lending the lock out.
			_ = conn.Conn().Close(ctx)
		}
		conn.Release()
	}, true, nil
}
