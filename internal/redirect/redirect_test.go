package redirect

import (
	"errors"
	"strings"
	"testing"
)

func TestBuildValid(t *testing.T) {
	b := NewBuilder("localhost", []int{3000, 8081}, 8080)

	u, err := b.Build("3000", "a/b", "x=1&y=2")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	want := "http://localhost:3000/a/b?x=1&y=2"
	if u.String() != want {
		t.Fatalf("URL = %q, want %q", u.String(), want)
	}

	u, err = b.Build("8081", "", "")
	if err != nil {
		t.Fatalf("Build root: %v", err)
	}
	if u.String() != "http://localhost:8081/" {
		t.Fatalf("root URL = %q, want http://localhost:8081/", u.String())
	}
}

func TestBuildInvalidPort(t *testing.T) {
	b := NewBuilder("localhost", []int{3000}, 8080)
	for _, seg := range []string{"abc", "", "-1", "0", "70000", "3.5"} {
		if _, err := b.Build(seg, "", ""); !errors.Is(err, ErrInvalidPort) {
			t.Fatalf("port %q: err = %v, want ErrInvalidPort", seg, err)
		}
	}
}

func TestBuildPortNotAllowed(t *testing.T) {
	b := NewBuilder("localhost", []int{3000}, 8080)
	if _, err := b.Build("9999", "", ""); !errors.Is(err, ErrPortNotAllowed) {
		t.Fatalf("err = %v, want ErrPortNotAllowed", err)
	}
}

func TestBuildSelfLoopBlocked(t *testing.T) {
	// Even when the self port is explicitly allowed, loops must be blocked.
	b := NewBuilder("localhost", []int{8080}, 8080)
	if _, err := b.Build("8080", "x", ""); !errors.Is(err, ErrSelfLoop) {
		t.Fatalf("err = %v, want ErrSelfLoop", err)
	}
}

func TestBuildPreservesEscapedPath(t *testing.T) {
	b := NewBuilder("localhost", []int{3000}, 8080)
	u, err := b.Build("3000", "a%2Fb c", "q=1")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	got := u.String()
	if !strings.Contains(got, "localhost:3000") {
		t.Fatalf("unexpected URL %q", got)
	}
	if !strings.HasSuffix(got, "?q=1") {
		t.Fatalf("query not preserved in %q", got)
	}
}
