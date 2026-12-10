package pp

import (
	"context"
	"errors"
	"net"
	"syscall"
	"testing"

	"github.com/vinayprograms/karya/internal/config"
)

type tailListener struct{ net.Listener }

func (tailListener) Addr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(100, 127, 255, 255), Port: 8888}
}

func TestTailListen(t *testing.T) {
	// Exercise the public entry point without reaching interface lookup or a socket.
	if _, _, err := Listen(config.PP{Port: -1, Tailscale: true}); err != invalid {
		t.Fatal(err)
	}
	for _, mode := range []string{"unsupported", "lookup", "addresses", "missing", "open", "success", "mapped", "loopback", "invalid-port", "invalid-origin"} {
		t.Run(mode, func(t *testing.T) {
			fail := errors.New("failed")
			controlCalls := 0
			var control socketControl = func(string, string, syscall.RawConn) error { controlCalls++; return nil }
			if mode == "unsupported" {
				control = nil
			}
			c := config.PP{Tailscale: mode != "loopback", Port: 8888}
			if mode == "mapped" {
				c.Origin = "https://Example.org"
			}
			if mode == "invalid-port" {
				c.Port = -1
			}
			if mode == "invalid-origin" {
				c.Origin = "http://example.org"
			}
			iface := &net.Interface{Name: "tailscale0"}
			opens := 0
			l, o, err := listen(c, func(name string) (*net.Interface, error) {
				if name != "tailscale0" || mode == "unsupported" || mode == "loopback" {
					t.Fatal(name)
				}
				if mode == "lookup" {
					return nil, fail
				}
				return iface, nil
			}, func(i *net.Interface) ([]net.Addr, error) {
				if i != iface {
					t.Fatal(i)
				}
				if mode == "addresses" {
					return nil, fail
				}
				a := []net.Addr{&net.IPNet{IP: net.ParseIP("100.128.0.0")}, &net.IPNet{IP: net.ParseIP("100.63.255.255")}, &net.IPNet{IP: net.ParseIP("fd00::1")}}
				if mode != "missing" {
					a = append(a, &net.IPNet{IP: net.ParseIP("100.127.255.255")})
				}
				return a, nil
			}, func(lc *net.ListenConfig, _ context.Context, n, a string) (net.Listener, error) {
				opens++
				if n != "tcp4" {
					t.Fatal(n)
				}
				if mode == "loopback" {
					if lc.Control != nil || a != "127.0.0.1:8888" {
						t.Fatal(a)
					}
				} else {
					if a != "100.127.255.255:8888" || lc.Control == nil {
						t.Fatal(a)
					}
					lc.Control(n, a, nil)
				}
				if mode == "open" {
					return nil, fail
				}
				return tailListener{}, nil
			}, control)
			switch mode {
			case "open", "mapped", "success":
				if controlCalls != 1 {
					t.Fatal(controlCalls)
				}
				fallthrough
			case "loopback":
				if opens != 1 {
					t.Fatal(opens)
				}
			default:
				if opens != 0 {
					t.Fatal(opens)
				}
			}
			switch mode {
			case "mapped", "success", "loopback":
				want := "http://100.127.255.255:8888"
				if mode == "mapped" {
					want = "https://example.org"
				}
				if l == nil || err != nil || o != want {
					t.Fatal(l, o, err)
				}
			default:
				if l != nil || o != "" || err == nil {
					t.Fatal(l, o, err)
				}
			}
		})
	}
}
