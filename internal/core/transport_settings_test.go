package core

import "testing"

func TestParseSSHPort(t *testing.T) {
	for in, want := range map[string]int{"": 0, " ": 0, "22": 22, "65535": 65535, " 2222 ": 2222} {
		if got, err := ParseSSHPort(in); err != nil || got != want {
			t.Errorf("%q = %d, %v", in, got, err)
		}
	}
	for _, in := range []string{"0", "-1", "65536", "ssh", "22x"} {
		if _, err := ParseSSHPort(in); err != ErrSSHPort {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestInheritAndSameTransport(t *testing.T) {
	parent := Profile{DisableTLS: true, SSHHost: "jump", SSHPort: 2222, SSHKey: "k", SSHKnownHosts: "kh", SSHAuth: "key", SSHSecret: "s", CAFile: "ca", TLSName: "n", Nick: "keep"}
	child := Profile{Nick: "child", Backend: parent.Backend}
	if SameTransport(parent, child) {
		t.Fatal("different routes reported equal")
	}
	InheritTransport(parent, &child)
	if !SameTransport(parent, child) || child.Nick != "child" {
		t.Fatalf("%+v", child)
	}
}
