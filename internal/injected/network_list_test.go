package injected

// Changes made to the account's networks elsewhere, such as on the website.

import (
	"encoding/json"
	"testing"
	"time"
)

func (c *Client) serverLabel(id string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if b := c.buffers[c.keys[id+"\x00@status"]]; b != nil {
		return b.wire.Local["server"]
	}
	return ""
}

func (c *Client) storedHost(id string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var n Network
	_ = json.Unmarshal(c.servers[id], &n)
	return n.Host
}

func (f *fakeInjected) website(edit func(string, map[string]any), ids ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.edit, f.nets = edit, ids
}

func TestNetworkListIsReadPeriodically(t *testing.T) {
	f := newFake(t, false)
	f.listEvery = 20 * time.Millisecond
	c, _ := startFake(t, f)

	f.website(func(id string, n map[string]any) { n["name"] = "Net" + id }, "7", "9")
	eventually(t, "rename and addition", func() bool { return c.serverLabel("7") == "Net7" && c.serverLabel("9") == "Net9" })

	f.website(func(id string, n map[string]any) { n["name"] = "Net" + id }, "9")
	eventually(t, "removal", func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		_, kept := c.servers["7"]
		_, buffer := c.keys["7\x00#go"]
		return !kept && !buffer
	})
}

func TestConnectionStateWithNewAddressReadsTheList(t *testing.T) {
	f := newFake(t, false)
	c, _ := startFake(t, f)
	eventually(t, "the stream", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.streams) > 0 })
	lists := func() int { return len(f.called("GET", "/networks")) }
	before := lists()

	// The address as listed asks for nothing.
	f.emit("connection-state", map[string]any{"status": "connected", "host": "irc.libera.chat", "port": 6697, "ssl": true})
	f.website(func(_ string, n map[string]any) { n["host"], n["name"] = "irc.example", "Example" }, "7")
	f.emit("connection-state", map[string]any{"status": "connecting", "host": "irc.example", "port": 6697, "ssl": true})
	eventually(t, "the new address", func() bool { return c.storedHost("7") == "irc.example" && c.serverLabel("7") == "Example" })
	if got := lists() - before; got != 1 {
		t.Errorf("list read %d times", got)
	}
}

func TestOlderNetworkListIsNotApplied(t *testing.T) {
	f := newFake(t, false)
	c, _ := startFake(t, f)
	c.mu.Lock()
	generation := c.generation
	c.mu.Unlock()
	c.registerNetwork(Network{ID: "new", Name: "New", Host: "irc.new.example", Port: 6697, Nickname: "me"})
	c.applyNetworks(nil, generation)
	if c.serverLabel("new") != "New" || c.serverLabel("7") != "Libera" {
		t.Error("a list from before the change removed networks")
	}
}

func TestRemovedNetworkIsNotReopenedByLateLoading(t *testing.T) {
	c := newAPITestClient(&apiClient{})
	network := Network{ID: "n", Name: "Net", Host: "irc.example", Port: 6697, Nickname: "me"}
	c.registerNetwork(network)
	c.mu.Lock()
	c.removeNetwork("n")
	c.notice("n", "Injected: could not load channels")
	left := len(c.buffers)
	c.mu.Unlock()
	if left != 0 {
		t.Fatalf("%d buffers reopened", left)
	}
	c.registerNetwork(network)
	if c.serverLabel("n") != "Net" {
		t.Error("a network added again has no buffers")
	}
}
