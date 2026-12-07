// Package valkey implements shared rate limiting with atomic scripts.
package valkey

import (
	"context"
	"fmt"
	"strconv"
	"time"

	rl "github.com/go-hypercube/go-hypercube/ratelimiter"
	"github.com/go-hypercube/go-hypercube/ratelimiter/engine"
	"github.com/valkey-io/valkey-go"
)

// Limiter borrows a client; the caller owns its lifecycle.
type Limiter struct {
	client valkey.Client
	policy rl.Policy
	scope  string
}

// New binds a policy and namespace to a borrowed client.
func New(client valkey.Client, p rl.Policy, namespace string) (*Limiter, error) {
	p, err := p.Normalize()
	if err != nil {
		return nil, err
	}
	if p.Algorithm == rl.FixedWindow && p.Period%time.Millisecond != 0 {
		return nil, fmt.Errorf("%w: fixed_window requires whole milliseconds", rl.ErrInvalidPolicy)
	}
	if client == nil {
		return nil, fmt.Errorf("ratelimiter: nil client")
	}
	return &Limiter{client: client, policy: p, scope: p.Scope(namespace)}, nil
}

// Allow atomically admits a weighted request. It never retries transport errors.
func (l *Limiter) Allow(ctx context.Context, key string, cost int64) (rl.Result, error) {
	storageKey := "hypercube:ratelimiter:{" + l.scope + ":" + rl.Key(key) + "}"
	if l.policy.Algorithm == rl.FixedWindow {
		if cost <= 0 {
			return rl.Result{}, rl.ErrInvalidCost
		}
		if err := ctx.Err(); err != nil {
			return rl.Result{}, err
		}
		cmd := l.client.B().Eval().Script(engine.FixedScript).Numkeys(1).Key(storageKey).Arg(strconv.FormatInt(cost, 10), strconv.FormatInt(l.policy.Limit, 10), strconv.FormatInt(l.policy.Period.Microseconds(), 10)).Build()
		reply, err := l.client.Do(ctx, cmd).AsIntSlice()
		if err != nil {
			return rl.Result{}, fmt.Errorf("fixed_window INCREX requires Valkey 9.2+: %w", err)
		}
		return engine.FixedResult(reply, l.policy.Limit, cost)
	}
	return engine.RedisAllow(ctx, storageKey, cost, l.policy, l.read, l.commit)
}

var _ rl.Limiter = (*Limiter)(nil)

func (l *Limiter) read(ctx context.Context, key string) (string, int64, error) {
	a, e := l.client.Do(ctx, l.client.B().Eval().Script(engine.ReadScript).Numkeys(1).Key(key).Build()).ToArray()
	if e != nil {
		return "", 0, e
	}
	if len(a) != 3 {
		return "", 0, fmt.Errorf("invalid script result")
	}
	raw, e := a[0].ToString()
	if e != nil {
		return "", 0, e
	}
	sec, e := a[1].ToString()
	if e != nil {
		return "", 0, e
	}
	us, e := a[2].ToString()
	if e != nil {
		return "", 0, e
	}
	now, e := engine.ParseTime(sec, us)
	return raw, now, e
}

func (l *Limiter) commit(ctx context.Context, key, old, next string, expires int64) (bool, error) {
	n, e := l.client.Do(ctx, l.client.B().Eval().Script(engine.CommitScript).Numkeys(1).Key(key).Arg(old, next, strconv.FormatInt(expires, 10)).Build()).ToInt64()
	return n == 1, e
}
