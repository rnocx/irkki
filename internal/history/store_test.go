package history

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestRoundTripAndOrder(t *testing.T) {
	s := open(t)
	base := time.Unix(1_700_000_000, 0)
	for i, text := range []string{"one", "two", "three"} {
		s.Add(Record{Profile: "p", Buffer: "#Go", Key: "#go", At: base.Add(time.Duration(i) * time.Minute), Author: "al", Text: text})
	}
	s.Flush()
	got, err := s.Before("p", "#go", time.Time{}, 10)
	if err != nil || len(got) != 3 || got[0].Text != "one" || got[2].Text != "three" {
		t.Fatalf("got %+v err %v", got, err)
	}
	older, _ := s.Before("p", "#go", base.Add(time.Minute), 10)
	if len(older) != 1 || older[0].Text != "one" {
		t.Fatalf("older %+v", older)
	}
}

func TestMessageIDsDeduplicate(t *testing.T) {
	s := open(t)
	r := Record{Profile: "p", Buffer: "#a", Key: "#a", MsgID: "m1", At: time.Now(), Text: "hi"}
	s.Add(r)
	s.Add(r)
	s.Flush()
	s.Add(r)
	s.Flush()
	got, _ := s.Before("p", "#a", time.Time{}, 10)
	if len(got) != 1 {
		t.Fatalf("want one row, got %d", len(got))
	}
}

func TestSearchIsLiteralAndScoped(t *testing.T) {
	s := open(t)
	now := time.Now()
	s.Add(Record{Profile: "p", Buffer: "#a", Key: "#a", At: now, Author: "bob", Text: "100% sure_thing"})
	s.Add(Record{Profile: "p", Buffer: "#b", Key: "#b", At: now.Add(time.Second), Author: "amy", Text: "1000 sureXthing"})
	s.Add(Record{Profile: "q", Buffer: "#a", Key: "#a", At: now.Add(2 * time.Second), Author: "bob", Text: "100% elsewhere"})
	s.Flush()
	got, err := s.Search(Query{Text: "100% sure_"})
	if err != nil || len(got) != 1 || got[0].Author != "bob" {
		t.Fatalf("wildcards must be literal: %+v %v", got, err)
	}
	got, _ = s.Search(Query{Text: "100%", Profile: "p"})
	if len(got) != 1 {
		t.Fatalf("profile scope: %+v", got)
	}
	got, _ = s.Search(Query{Author: "AMY"})
	if len(got) != 1 || got[0].Buffer != "#b" {
		t.Fatalf("author filter: %+v", got)
	}
	if _, err := s.Search(Query{}); err == nil {
		t.Fatal("empty search should fail")
	}
}

func TestFileIsPrivateAndNilStoreIsSafe(t *testing.T) {
	var nilStore *Store
	nilStore.Add(Record{Profile: "p", Text: "x"})
	nilStore.Flush()
	if got, err := nilStore.Search(Query{Text: "x"}); got != nil || err != nil {
		t.Fatal("nil store should answer empty")
	}
	if runtime.GOOS == "windows" {
		return
	}
	path := filepath.Join(t.TempDir(), "h.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}
}

func TestDeleteProfile(t *testing.T) {
	s := open(t)
	s.Add(Record{Profile: "p", Buffer: "#a", Key: "#a", At: time.Now(), Text: "x"})
	s.Add(Record{Profile: "q", Buffer: "#a", Key: "#a", At: time.Now(), Text: "y"})
	s.Flush()
	n, _ := s.Delete("p")
	left, _ := s.Search(Query{Text: "y"})
	if n != 1 || len(left) != 1 {
		t.Fatalf("deleted %d, left %+v", n, left)
	}
}
