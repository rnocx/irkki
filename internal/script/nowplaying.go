package script

import (
	"context"

	"github.com/rnocx/irkki/internal/nowplaying"
	lua "github.com/yuin/gopher-lua"
)

func (s *Script) apiNowPlaying(L *lua.LState) int {
	if !s.granted(PermMedia) {
		L.RaiseError("irkki.nowplaying needs the %q permission", PermMedia)
	}
	fn := L.CheckFunction(1)
	if !s.mediaBusy.CompareAndSwap(false, true) {
		L.RaiseError("a media query is already in progress")
	}
	collect := s.collectMedia
	if collect == nil {
		collect = nowplaying.Read
	}
	go func() {
		defer s.mediaBusy.Store(false)
		track, err := collect(s.runCtx)
		s.callWith(fn, func(L *lua.LState) []lua.LValue {
			if err != nil {
				return []lua.LValue{lua.LString(err.Error()), lua.LNil}
			}
			if track == nil {
				return []lua.LValue{lua.LNil, lua.LNil}
			}
			t := L.CreateTable(0, 5)
			t.RawSetString("title", lua.LString(track.Title))
			t.RawSetString("artist", lua.LString(track.Artist))
			t.RawSetString("album", lua.LString(track.Album))
			t.RawSetString("player", lua.LString(track.Player))
			t.RawSetString("playing", lua.LBool(track.Playing))
			return []lua.LValue{lua.LNil, t}
		})
	}()
	return 0
}

// mediaCollector is injectable for deterministic async/lifecycle tests.
type mediaCollector func(context.Context) (*nowplaying.Track, error)
