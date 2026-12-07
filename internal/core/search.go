package core

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/rnocx/irkki/internal/history"
	"github.com/rnocx/irkki/internal/irc"
)

// SearchSpec is a parsed /search command.
type SearchSpec struct {
	Text string // words to find, matched as a case-insensitive substring
	From string // author nick
	In   string // buffer name
	Net  string // network name, matched case-insensitively
}

// SearchLimit caps how many hits a search shows.
const SearchLimit = 200

// SearchUsage is shown when /search gets nothing usable.
const SearchUsage = "Usage: /search [from:nick] [in:#channel] [net:network] words"

// ParseSearch reads "from:nick in:#chan net:libera some words". The filters can
// sit anywhere, and everything else is the text to find.
func ParseSearch(args string) (SearchSpec, error) {
	var s SearchSpec
	var words []string
	for _, f := range strings.Fields(args) {
		key, val, ok := strings.Cut(f, ":")
		if ok && val != "" {
			switch strings.ToLower(key) {
			case "from":
				s.From = val
				continue
			case "in":
				s.In = val
				continue
			case "net":
				s.Net = val
				continue
			}
		}
		words = append(words, f)
	}
	s.Text = strings.Join(words, " ")
	if s.Text == "" && s.From == "" {
		return s, errors.New(SearchUsage)
	}
	return s, nil
}

// SearchNet names one network whose history can be searched.
type SearchNet struct {
	ID, Name string
	Roster   *irc.Roster
}

// SearchHit is one result, labelled with its network.
type SearchHit struct {
	Net    string
	Record history.Record
}

// RunSearch looks through each network's log and returns the newest hits first.
func RunSearch(spec SearchSpec, nets []SearchNet) ([]SearchHit, error) {
	store := History()
	if store == nil {
		return nil, errors.New("history is off or unavailable (see [history] in config.toml)")
	}
	store.Flush()
	var hits []SearchHit
	for _, n := range nets {
		if spec.Net != "" && !strings.EqualFold(spec.Net, n.Name) {
			continue
		}
		q := history.Query{Text: spec.Text, Author: spec.From, Profile: n.ID, Limit: SearchLimit}
		if spec.In != "" {
			q.Key = spec.In
			if n.Roster != nil {
				q.Key = n.Roster.Fold(spec.In)
			}
		}
		recs, err := store.Search(q)
		if err != nil {
			return nil, err
		}
		for _, r := range recs {
			hits = append(hits, SearchHit{Net: n.Name, Record: r})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Record.At.After(hits[j].Record.At) })
	if len(hits) > SearchLimit {
		hits = hits[:SearchLimit]
	}
	return hits, nil
}

// Line renders a hit as one plain line, oldest-style: date, place, speaker, text.
func (h SearchHit) Line() string {
	r := h.Record
	when := r.At.Local().Format("2006-01-02 15:04")
	if r.Action {
		return fmt.Sprintf("%s %s/%s * %s %s", when, h.Net, r.Buffer, r.Author, r.Text)
	}
	return fmt.Sprintf("%s %s/%s <%s> %s", when, h.Net, r.Buffer, r.Author, r.Text)
}
