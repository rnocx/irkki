package irc

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// BouncerNetwork is the subset of soju's bouncer-network attributes that
// Irkki can safely edit through the standard BOUNCER control protocol.
type BouncerNetwork struct {
	ID, Name, Host, Nickname, Username, Realname, Password string
	Port                                                   int
	TLS                                                    bool
	// Clear names the optional attributes a change removes (nickname,
	// username, realname); an empty field alone leaves the value as it is.
	Clear []string
}

func (c *Client) AddBouncerNetwork(n BouncerNetwork) error {
	if !c.HasCapability("soju.im/bouncer-networks") && !c.HasCapability("draft/bouncer-networks") {
		return errors.New("soju network management unavailable")
	}
	attrs, err := bouncerNetworkAttrs(n, false)
	if err != nil {
		return err
	}
	return c.write("BOUNCER ADDNETWORK :" + encodeBouncerAttrs(attrs))
}

func (c *Client) ChangeBouncerNetwork(n BouncerNetwork) error {
	if !c.HasCapability("soju.im/bouncer-networks") && !c.HasCapability("draft/bouncer-networks") {
		return errors.New("soju network management unavailable")
	}
	if !validBouncerNetworkID(n.ID) {
		return errors.New("invalid soju network ID")
	}
	attrs, err := bouncerNetworkAttrs(n, true)
	if err != nil {
		return err
	}
	return c.write("BOUNCER CHANGENETWORK " + n.ID + " :" + encodeBouncerAttrs(attrs))
}

func (c *Client) DeleteBouncerNetwork(id string) error {
	if !c.HasCapability("soju.im/bouncer-networks") && !c.HasCapability("draft/bouncer-networks") {
		return errors.New("soju network management unavailable")
	}
	if !validBouncerNetworkID(id) {
		return errors.New("invalid soju network ID")
	}
	return c.write("BOUNCER DELNETWORK " + id)
}

func validBouncerNetworkID(id string) bool {
	n, err := strconv.ParseInt(id, 10, 64)
	return err == nil && n > 0
}

func bouncerNetworkAttrs(n BouncerNetwork, change bool) (map[string]string, error) {
	attrs := map[string]string{}
	if n.Name != "" {
		attrs["name"] = n.Name
	}
	if n.Host != "" {
		attrs["host"] = n.Host
	}
	if n.Port > 0 {
		attrs["port"] = strconv.Itoa(n.Port)
	}
	if n.Host == "" || n.Port < 1 || n.Port > 65535 {
		return nil, errors.New("soju network needs a valid host and port")
	}
	if !change && n.Name == "" {
		return nil, errors.New("soju network needs a name")
	}
	attrs["tls"] = map[bool]string{true: "1", false: "0"}[n.TLS]
	for key, value := range map[string]string{"nickname": n.Nickname, "username": n.Username, "realname": n.Realname, "pass": n.Password} {
		if value != "" {
			attrs[key] = value
		}
	}
	if change {
		for _, key := range n.Clear {
			switch key {
			case "nickname", "username", "realname":
				if _, set := attrs[key]; !set {
					attrs[key] = ""
				}
			}
		}
	}
	return attrs, nil
}

func encodeBouncerAttrs(attrs map[string]string) string {
	keys := make([]string, 0, len(attrs))
	for key := range attrs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var out []string
	for _, key := range keys {
		value := strings.NewReplacer("\\", "\\\\", ";", "\\:", " ", "\\s", "\r", "\\r", "\n", "\\n").Replace(attrs[key])
		out = append(out, fmt.Sprintf("%s=%s", key, value))
	}
	return strings.Join(out, ";")
}
