package nowplaying

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

const mprisPlayer = "org.mpris.MediaPlayer2.Player"

func readPlatform(ctx context.Context) (*Track, error) {
	conn, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if err != nil {
		return nil, errors.New("could not connect to the desktop D-Bus session")
	}
	defer conn.Close()
	var names []string
	if err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.ListNames", 0).Store(&names); err != nil {
		return nil, errors.New("could not list desktop media players")
	}
	sort.Strings(names)
	var paused *Track
	for _, name := range names {
		if !strings.HasPrefix(name, "org.mpris.MediaPlayer2.") {
			continue
		}
		// One unresponsive player must not consume the whole query budget.
		playerCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		var properties map[string]dbus.Variant
		err := conn.Object(name, "/org/mpris/MediaPlayer2").CallWithContext(playerCtx,
			"org.freedesktop.DBus.Properties.GetAll", 0, mprisPlayer).Store(&properties)
		cancel()
		if err != nil {
			continue
		}
		track := mprisTrack(name, properties)
		if track == nil {
			continue
		}
		if track.Playing {
			return track, nil
		}
		if paused == nil {
			paused = track
		}
	}
	return paused, nil
}

func mprisTrack(name string, properties map[string]dbus.Variant) *Track {
	status, _ := properties["PlaybackStatus"].Value().(string)
	if status != "Playing" && status != "Paused" {
		return nil
	}
	metadata, _ := properties["Metadata"].Value().(map[string]dbus.Variant)
	title, _ := metadata["xesam:title"].Value().(string)
	if strings.TrimSpace(title) == "" {
		return nil
	}
	artist, _ := metadata["xesam:artist"].Value().([]string)
	album, _ := metadata["xesam:album"].Value().(string)
	return &Track{Title: title, Artist: strings.Join(artist, ", "), Album: album,
		Player: strings.TrimPrefix(name, "org.mpris.MediaPlayer2."), Playing: status == "Playing"}
}
