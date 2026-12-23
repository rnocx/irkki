package otr

import "sync"

// What Account.Session reports can change with no line to show for it, such as
// when the peer ends the session, so a frontend that only draws on events has
// to be told.
var watchers struct {
	sync.Mutex
	next int
	fn   map[int]func()
}

// Watch calls fn after the state Account.Session reports changes, on any
// account, until cancel is called. fn runs with that account locked: it must
// not block or call back into it.
func Watch(fn func()) (cancel func()) {
	watchers.Lock()
	defer watchers.Unlock()
	if watchers.fn == nil {
		watchers.fn = map[int]func(){}
	}
	id := watchers.next
	watchers.next++
	watchers.fn[id] = fn
	return func() {
		watchers.Lock()
		defer watchers.Unlock()
		delete(watchers.fn, id)
	}
}

func changed() {
	watchers.Lock()
	fns := make([]func(), 0, len(watchers.fn))
	for _, fn := range watchers.fn {
		fns = append(fns, fn)
	}
	watchers.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// setSession records what Session reports and tells the watchers of a change.
func (a *Account) setSession(peer string, lock Lock) {
	if old, had := a.sessions.Swap(Fold(peer), lock); !had || old.(Lock) != lock {
		changed()
	}
}
