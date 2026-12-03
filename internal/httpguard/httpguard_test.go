package httpguard

import (
	"crypto/rand"
	"testing"
)

func TestHostAllowed(t *testing.T) {
	ports := []int{8190, 18190}
	for host, want := range map[string]bool{
		"127.0.0.1:8190":    true,
		"localhost:18190":   true,
		"127.0.0.1:8191":    false,
		"127.0.0.1":         false,
		"evil.example:8190": false,
		"[::1]:8190":        false,
		"":                  false,
	} {
		if got := HostAllowed(host, ports); got != want {
			t.Errorf("HostAllowed(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestOriginAllowed(t *testing.T) {
	ports := []int{8190}
	for origin, want := range map[string]bool{
		"":                       true,
		"http://127.0.0.1:8190":  true,
		"http://localhost:8190":  true,
		"https://127.0.0.1:8190": false,
		"http://127.0.0.1:8191":  false,
		"http://evil.example":    false,
		"null":                   false,
	} {
		if got := OriginAllowed(origin, ports); got != want {
			t.Errorf("OriginAllowed(%q) = %v, want %v", origin, got, want)
		}
	}
}

// TestBearerMatches makes its token at run time: no file holds a token, also
// not a made-up one. A failure names the case, not the header.
func TestBearerMatches(t *testing.T) {
	want := rand.Text()
	for _, c := range []struct {
		name, header string
		ok           bool
	}{
		{"the right token", "Bearer " + want, true},
		{"the scheme in lower case", "bearer " + want, true},
		{"spaces around the parts", "  Bearer  " + want + " ", true},
		{"one character more", "Bearer " + want + "x", false},
		{"one character less", "Bearer " + want[:len(want)-1], false},
		{"another scheme", "Basic " + want, false},
		{"no scheme", want, false},
		{"no token", "Bearer", false},
		{"no header", "", false},
	} {
		if got := BearerMatches(c.header, want); got != c.ok {
			t.Errorf("%s: BearerMatches = %v, want %v", c.name, got, c.ok)
		}
	}
	if BearerMatches("Bearer ", "") || BearerMatches("Bearer x", "") {
		t.Error("an empty token must never match")
	}
}

// TestLANHostAllowed: the LAN listener accepts only <listed host>:<LAN port>.
// The host of the main listener, another port, a host that is not listed and
// an empty list are refused.
func TestLANHostAllowed(t *testing.T) {
	hosts := []string{"192.168.1.20", "horus-pc.lan"}
	for host, want := range map[string]bool{
		"192.168.1.20:8191":  true,
		"HORUS-PC.lan:8191":  true,
		"192.168.1.20:8190":  false,
		"192.168.1.20":       false,
		"192.168.1.21:8191":  false,
		"127.0.0.1:8191":     false,
		"localhost:8191":     false,
		"evil.example:8191":  false,
		"192.168.1.20:81911": false,
		":8191":              false,
		"":                   false,
	} {
		if got := LANHostAllowed(host, hosts, 8191); got != want {
			t.Errorf("LANHostAllowed(%q) = %v, want %v", host, got, want)
		}
	}
	for _, empty := range [][]string{nil, {}, {""}} {
		if LANHostAllowed("192.168.1.20:8191", empty, 8191) || LANHostAllowed(":8191", empty, 8191) {
			t.Errorf("the list %q accepts a Host header", empty)
		}
	}
}

// TestLANOriginAllowed: no Origin header, or the origin of the LAN listener
// itself.
func TestLANOriginAllowed(t *testing.T) {
	hosts := []string{"192.168.1.20"}
	for origin, want := range map[string]bool{
		"":                          true,
		"http://192.168.1.20:8191":  true,
		"https://192.168.1.20:8191": false,
		"http://192.168.1.20:8190":  false,
		"http://127.0.0.1:8190":     false,
		"http://evil.example":       false,
		"null":                      false,
	} {
		if got := LANOriginAllowed(origin, hosts, 8191); got != want {
			t.Errorf("LANOriginAllowed(%q) = %v, want %v", origin, got, want)
		}
	}
	if LANOriginAllowed("http://192.168.1.20:8191", nil, 8191) {
		t.Error("an empty list accepts an Origin header")
	}
}
