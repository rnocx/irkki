package share

import (
	"context"
	"time"
)

// SendPaced sends literal message strings through the supplied sender. It never
// interprets slash commands. Cancellation stops messages not already in flight.
func SendPaced(ctx context.Context, messages []string, spacing time.Duration, send func(string) error, onSent func(int, string)) error {
	for i, line := range messages {
		if i > 0 {
			timer := time.NewTimer(spacing)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := send(line); err != nil {
			return err
		}
		if onSent != nil {
			onSent(i+1, line)
		}
	}
	return nil
}
