package injected

import (
	"context"
	"encoding/json"
	"github.com/rnocx/irkki/internal/otr"
	"github.com/rnocx/irkki/internal/relay"
	"sync"
	"sync/atomic"
	"time"
)

type echoRecord struct {
	buffer        relay.ID
	sender, text  string
	action, local bool
	at            time.Time
	line          relay.Line
}
type Client struct {
	// Set once the server is seen sending timestamps as ISO 8601 strings, so
	// read markers are written back in the same form.
	stringTimes atomic.Bool
	lastSync    atomic.Int64
	streamLive  atomic.Bool
	syncPhase   atomic.Value // string, last reported foreground state
	accountName string
	discovering map[string]bool
	// generation counts changes to servers, so an older list is not applied
	// over a newer change.
	generation   int
	refreshing   atomic.Bool
	gone         map[string]bool // networks removed this session
	apiHydrating bool
	apiPending   []apiEvent
	historyMu    sync.Mutex
	historyPages map[relay.ID]*historyPage
	typingMu     sync.Mutex
	typingSent   map[string]typingUpdate
	echoes       []echoRecord
	ctx          context.Context
	cancel       context.CancelFunc
	done         chan struct{}
	events       chan relay.Event
	mu           sync.Mutex
	readMu       sync.Mutex
	buffers      map[relay.ID]*buffer
	background   backgroundQueue
	dismissed    map[string]bool // private conversations closed this session
	keys         map[string]relay.ID
	servers      map[string]json.RawMessage
	nicks        map[string]string
	lastseen     map[string]int64
	readPending  map[string]bool // networks whose read markers haven't loaded yet
	syncReady    bool
	// listSkipped is set when a network list arrived before syncReady and was
	// not applied.
	listSkipped bool
	// streamDown is set while there is no live stream. gaps holds, by buffer,
	// where history stopped before a gap that has not loaded yet, filled the
	// buffers already brought up to date since the last drop, and fillFailed
	// is set while loading keeps failing.
	streamDown, fillFailed bool
	gaps                   map[relay.ID]int64
	filled                 map[relay.ID]bool
	sequence               relay.ID
	lineSequence           relay.ID
	api                    *apiClient
	otrMu                  sync.Mutex
	otrs                   map[string]*otrState
	privates               sync.Map          // buffer id to privateRef, readable without mu
	ownPrefix              map[string]string // our nick!user@host per network, once seen
	prefixAsked            map[string]bool   // networks where we already asked the server for it
	otrSeen                map[string]time.Time
	otrJoin                otr.Joiner
}
type buffer struct {
	memberModes    map[string]string
	wire           relay.Buffer
	server, target string
	latest         int64
	// Latest history timestamp when the buffer first loaded with no read
	// marker. Older messages are not counted as unread, since nothing says
	// the user hasn't seen them.
	floor        int64
	seen         map[string]relay.ID
	seenOrder    []string
	fingerprints map[relay.ID]string
}

func (c *Client) Close() error {
	if c.cancel != nil {
		c.cancel()
	}
	return nil
}
func (c *Client) queue(r relay.Response) {
	select {
	case c.events <- relay.Event{Response: r}:
	case <-c.ctx.Done():
	case <-c.done:
	}
}
func (c *Client) Run(events chan<- relay.Event) {
	defer close(events)
	defer c.Close()
	go c.runAPI()
	forward := func(e relay.Event) bool {
		select {
		case events <- e:
			return true
		case <-c.ctx.Done():
			return false
		}
	}
	for {
		select {
		case e := <-c.events:
			if !forward(e) {
				return
			}
		case <-c.ctx.Done():
			return
		case <-c.done:
			for {
				select {
				case e := <-c.events:
					if !forward(e) {
						return
					}
				default:
					return
				}
			}
		}
	}
}
func str(v map[string]json.RawMessage, key string) string {
	return scalar(v[key])
}
func number(v map[string]json.RawMessage, key string) int64 {
	return millis(v[key])
}
func wireResponse(kind string, id relay.ID, value any, eventName string) relay.Response {
	body, _ := json.Marshal(value)
	return relay.Response{Code: 200, Type: kind, BufferID: id, Body: body, Event: eventName}
}

var _ relay.Session = (*Client)(nil)

func (c *Client) emitError(err error) {
	select {
	case c.events <- relay.Event{Err: err}:
	case <-c.ctx.Done():
	}
}

func (c *Client) AccountName() string { return c.accountName }

func (c *Client) TypingAvailable() bool { return c.APIScopeAllowed("send") }
