package nowplaying

import (
	"github.com/godbus/dbus/v5"
	"testing"
)

func TestMPRISMetadata(t *testing.T) {
	properties := map[string]dbus.Variant{
		"PlaybackStatus": dbus.MakeVariant("Playing"),
		"Metadata": dbus.MakeVariant(map[string]dbus.Variant{
			"xesam:title":  dbus.MakeVariant("Track"),
			"xesam:artist": dbus.MakeVariant([]string{"Artist A", "Artist B"}),
			"xesam:album":  dbus.MakeVariant("Album"),
		}),
	}
	track := mprisTrack("org.mpris.MediaPlayer2.spotify", properties)
	if track == nil || track.Artist != "Artist A, Artist B" || track.Title != "Track" || track.Player != "spotify" || !track.Playing {
		t.Fatalf("%+v", track)
	}
	properties["PlaybackStatus"] = dbus.MakeVariant("Paused")
	if track = mprisTrack("org.mpris.MediaPlayer2.spotify", properties); track == nil || track.Playing {
		t.Fatalf("%+v", track)
	}
	properties["PlaybackStatus"] = dbus.MakeVariant("Stopped")
	if mprisTrack("x", properties) != nil {
		t.Fatal("stopped track returned")
	}
	if mprisTrack("x", nil) != nil {
		t.Fatal("missing metadata returned")
	}
	properties["PlaybackStatus"] = dbus.MakeVariant("Playing")
	properties["Metadata"] = dbus.MakeVariant("wrong type")
	if mprisTrack("x", properties) != nil {
		t.Fatal("malformed metadata returned")
	}
}
