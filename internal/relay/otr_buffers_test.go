package relay

import "testing"

func TestMatchBufferName(t *testing.T) {
	for _, tc := range []struct {
		name, candidate string
		want            bool
	}{
		{"bob", "bob", true},
		{"Bob", "Libera / bob", true},
		{"bob", "injected.net.bob", true},
		{"bob", "injected.net.bobby", false},
		{"bob", "Libera / bobby", false},
		{"ob", "Libera / bob", false},
		{"", "bob", false},
	} {
		if got := MatchBufferName(tc.name, tc.candidate); got != tc.want {
			t.Errorf("%q vs %q = %v", tc.name, tc.candidate, got)
		}
	}
}

type otrRecorder struct {
	required []ID
	ops      []string
}

func (r *otrRecorder) OTRRequire(id ID) { r.required = append(r.required, id) }
func (r *otrRecorder) OTRControl(id ID, op, fp string) ([]string, error) {
	r.ops = append(r.ops, op+":"+fp)
	return []string{"ok"}, nil
}

func TestOTRByNameRoutesToTheBuffer(t *testing.T) {
	rec := &otrRecorder{}
	o := OTRByName{Session: rec, Find: func(name string) (ID, error) {
		if name == "bob" {
			return 9, nil
		}
		return 0, ErrNoOTRBuffer
	}}
	o.OTRRequire("bob")
	o.OTRRequire("nobody")
	if len(rec.required) != 1 || rec.required[0] != 9 {
		t.Errorf("required %v", rec.required)
	}
	if _, err := o.OTRControl("bob", "start", ""); err != nil || len(rec.ops) != 1 {
		t.Errorf("control: %v %v", err, rec.ops)
	}
	if _, err := o.OTRControl("nobody", "start", ""); err != ErrNoOTRBuffer {
		t.Errorf("unknown peer gave %v", err)
	}
}

func TestPickBufferNeverGuessesBetweenNetworks(t *testing.T) {
	buffers := map[string]ID{"Libera / bob": 1, "OFTC / bob": 2, "Libera / carol": 3, "Libera / [x]": 4}
	if id, err := PickBuffer("carol", buffers); err != nil || id != 3 {
		t.Errorf("unique bare name: %v %v", id, err)
	}
	if id, err := PickBuffer("OFTC / bob", buffers); err != nil || id != 2 {
		t.Errorf("full name: %v %v", id, err)
	}
	if _, err := PickBuffer("bob", buffers); err != ErrAmbiguousOTRBuffer {
		t.Errorf("same person on two networks gave %v", err)
	}
	if _, err := PickBuffer("nobody", buffers); err != ErrNoOTRBuffer {
		t.Errorf("unknown gave %v", err)
	}
	if id, err := PickBuffer("{X}", buffers); err != nil || id != 4 {
		t.Errorf("bracket nicknames fold like IRC: %v %v", id, err)
	}
}
