package completion

import "testing"

func TestTopicFill(t *testing.T) {
	cases := []struct {
		text   string
		cursor int
		topic  string
		want   string
		ok     bool
	}{
		{"/topic ", 7, "Go talk", "/topic Go talk", true},
		{"/TOPIC  ", 8, "Go talk", "/TOPIC Go talk", true},
		{"/topic ", 7, "", "", false},            // no topic to fill in
		{"/topic", 6, "Go talk", "", false},      // no space typed yet
		{"/topic new", 10, "Go talk", "", false}, // already typing one
		{"/topic ", 3, "Go talk", "", false},     // cursor not at the end
		{"/topical ", 9, "Go talk", "", false},
		{"/topic ", 7, "日本語 topic", "/topic 日本語 topic", true},
	}
	for _, c := range cases {
		got, ok := TopicFill(c.text, c.cursor, c.topic)
		if ok != c.ok || got != c.want {
			t.Errorf("TopicFill(%q, %d, %q) = %q, %v; want %q, %v", c.text, c.cursor, c.topic, got, ok, c.want, c.ok)
		}
	}
}
