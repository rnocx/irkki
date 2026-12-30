// Package backend selects buffer-oriented sessions without depending on a UI.
package backend

import (
	"context"
	"fmt"
	"github.com/rnocx/irkki/internal/injected"
	"github.com/rnocx/irkki/internal/relay"
	"github.com/rnocx/irkki/internal/relayapi"
)

func Connect(ctx context.Context, kind string, cfg relay.Config) (relay.Session, error) {
	switch kind {
	case "irkki":
		c, err := relayapi.Connect(ctx, cfg)
		if err != nil {
			return nil, err
		}
		return c, nil
	case "injected":
		return nil, fmt.Errorf("the Injected session backend is gone; edit this connection and use an API token")
	case "injected-api":
		c, err := injected.ConnectAPI(ctx, cfg)
		if err != nil {
			return nil, err
		}
		return c, nil
	case "weechat":
		c, err := relay.Connect(ctx, cfg)
		if err != nil {
			return nil, err
		}
		return c, nil
	default:
		return nil, fmt.Errorf("unsupported buffer backend")
	}
}
