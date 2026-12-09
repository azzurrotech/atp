// Package redirect builds and validates the target URL for
// /{port}/{rest...} requests.
package redirect

import (
	"errors"
	"net"
	"net/url"
	"strconv"
)

var (
	// ErrInvalidPort is returned when the port segment is not a number in [1, 65535].
	ErrInvalidPort = errors.New("redirect: invalid port")
	// ErrPortNotAllowed is returned when the port is not on the allowlist.
	ErrPortNotAllowed = errors.New("redirect: port not allowed")
	// ErrSelfLoop is returned when the redirect would target atp itself,
	// which would produce an infinite client-side redirect loop.
	ErrSelfLoop = errors.New("redirect: target port is atp's own port (loop blocked)")
)

// Builder validates and assembles redirect targets.
type Builder struct {
	targetHost string
	allowed    map[int]bool
	selfPort   int
}

// NewBuilder creates a Builder. allowedPorts may be empty, in which case no
// port is reachable (callers should always pass an explicit list).
func NewBuilder(targetHost string, allowedPorts []int, selfPort int) *Builder {
	set := make(map[int]bool, len(allowedPorts))
	for _, p := range allowedPorts {
		set[p] = true
	}
	return &Builder{targetHost: targetHost, allowed: set, selfPort: selfPort}
}

// Build assembles the absolute target URL for the given port segment and the
// escaped remainder of the original request path plus its raw query string.
func (b *Builder) Build(portSegment, restEscaped, rawQuery string) (*url.URL, error) {
	port, err := strconv.Atoi(portSegment)
	if err != nil || port < 1 || port > 65535 {
		return nil, ErrInvalidPort
	}
	if b.selfPort == port {
		return nil, ErrSelfLoop
	}
	if !b.allowed[port] {
		return nil, ErrPortNotAllowed
	}
	u := &url.URL{
		Scheme: "http",
		Host:   net.JoinHostPort(b.targetHost, strconv.Itoa(port)),
		Path:   "/" + restEscaped,
	}
	if rawQuery != "" {
		u.RawQuery = rawQuery
	}
	return u, nil
}
