package core

import (
	"context"
	"errors"
	"time"

	"github.com/rnocx/irkki/internal/share"
)

// ErrDestinationGone stops a paste when its conversation closed or the
// connection changed while lines were still queued.
var ErrDestinationGone = errors.New("destination changed or closed; sending stopped")

// Throttle limits progress callbacks. The final report (done) always passes.
type Throttle struct {
	Every time.Duration
	last  time.Time
}

func (t *Throttle) Allow(now time.Time, done bool) bool {
	if !done && now.Sub(t.last) < t.Every {
		return false
	}
	t.last = now
	return true
}

// OnUI runs check on the frontend's UI thread (through post) and returns its
// result, or the context error if the transfer was cancelled first.
func OnUI(ctx context.Context, post func(func()), check func() bool) (bool, error) {
	answer := make(chan bool, 1)
	post(func() { answer <- check() })
	select {
	case ok := <-answer:
		return ok, nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

// PasteSpacing is the delay between pasted lines in both frontends.
const PasteSpacing = 2 * time.Second

// Paste sends already-split literal messages one by one. Before every line it
// asks (on the UI thread) whether the destination is still valid; send returns
// whether the server echoes the line, so onSent can add a local line only when
// it does not. onSent runs on the worker goroutine and must dispatch itself.
func Paste(ctx context.Context, post func(func()), spacing time.Duration, messages []string, allowed func() bool, send func(string) (bool, error), onSent func(sent int, line string, echoed bool)) error {
	echoed := false
	return share.SendPaced(ctx, messages, spacing, func(line string) error {
		ok, err := OnUI(ctx, post, allowed)
		if err != nil {
			return err
		}
		if !ok {
			return ErrDestinationGone
		}
		echoed, err = send(line)
		return err
	}, func(sent int, line string) {
		if onSent != nil {
			onSent(sent, line, echoed)
		}
	})
}
