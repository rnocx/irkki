package core

import "testing"

func TestCounters(t *testing.T) {
	c := NewCounters()
	c.Add("#a", false)
	c.Add("#a", true)
	c.Add("#a", true)
	if c.Unread("#a") != 3 || c.Highlights("#a") != 2 || c.Unread("#b") != 0 {
		t.Fatal("add")
	}
	c.Rename("#a", "#c")
	if c.Unread("#a") != 0 || c.Highlights("#a") != 0 || c.Unread("#c") != 3 || c.Highlights("#c") != 2 {
		t.Fatal("rename")
	}
	c.Rename("#c", "#c")
	if c.Unread("#c") != 3 {
		t.Fatal("rename to same key lost counts")
	}
	c.Set("#c", -5, 4)
	if c.Unread("#c") != 0 || c.Highlights("#c") != 4 {
		t.Fatal("set clamps negatives")
	}
	c.Clear("#c")
	if c.Unread("#c") != 0 || c.Highlights("#c") != 0 {
		t.Fatal("clear")
	}
	c.Add("#d", true)
	c.Reset()
	if c.Unread("#d") != 0 || c.Highlights("#d") != 0 {
		t.Fatal("reset")
	}
}
