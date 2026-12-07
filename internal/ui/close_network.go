package ui

// closeNetwork removes a disconnected workspace group, not its saved profile.
// Connected networks must be disconnected first so this action never silently
// terminates an unrelated live session sharing the relay.
func (s *workspace) closeNetwork(v *view) {
	if v.ready {
		return
	}
	if s.dismissed == nil {
		s.dismissed = map[string]bool{}
	}
	removing := map[*view]bool{v: true}
	for _, n := range s.networks {
		if n.view.bouncerParent == v {
			removing[n.view] = true
		}
	}
	for target := range removing {
		s.dismissed[target.profile.ID] = true
		if target.relayOwner != nil {
			// Virtual relay groups do not own the shared socket or reconnect loop.
			target.generation++
			target.cancelPreviews()
			target.client = nil
			target.ready = false
			if state := target.relayOwner.relayState; state != nil {
				for id, binding := range state.bindings {
					if binding.view == target {
						delete(state.bindings, id)
					}
				}
				for key, group := range state.groups {
					if group == target {
						delete(state.groups, key)
					}
				}
			}
		} else {
			target.disconnect()
		}
	}
	oldActive := s.active
	s.syncing = true
	kept := make([]*networkTab, 0, len(s.networks))
	for _, n := range s.networks {
		if removing[n.view] {
			s.tabs.Remove(n.item)
		} else {
			kept = append(kept, n)
		}
	}
	s.networks = kept
	s.syncing = false
	if len(s.networks) == 0 {
		s.syncing = true
		s.attach(makeView(s.app, s.w))
		s.syncing = false
	}
	if oldActive == nil || removing[oldActive.view] {
		s.activate(s.networks[0].view)
		s.networks[0].view.render()
	} else {
		s.active = oldActive
		s.refreshTree()
	}
}
