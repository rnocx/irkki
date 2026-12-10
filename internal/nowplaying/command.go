//go:build darwin || windows

package nowplaying

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"time"
)

type limitedOutput struct{ bytes.Buffer }

func (b *limitedOutput) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 32*1024 {
		return 0, errors.New("media metadata is too large")
	}
	return b.Buffer.Write(p)
}

// Only platform-owned, fixed commands reach this function. Scripts cannot pass
// executable names, code, paths or media metadata into a command.
func queryCommand(ctx context.Context, name string, args ...string) (*Track, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	configureCommand(cmd)
	cmd.WaitDelay = time.Second
	var out limitedOutput
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, errors.New("could not read the system media session")
	}
	return decode(out.Bytes())
}
