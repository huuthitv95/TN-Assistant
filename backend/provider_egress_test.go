package main

import (
	"context"
	"errors"
	"net"
	"os"
	"testing"
)

type providerStaticResolver struct {
	ips []net.IP
	err error
}

func (r providerStaticResolver) LookupIP(context.Context, string, string) ([]net.IP, error) {
	return r.ips, r.err
}

func TestProviderDestinationAllowed(t *testing.T) {
	old := os.Getenv(providerPrivateHostsEnv)
	t.Cleanup(func() { _ = os.Setenv(providerPrivateHostsEnv, old) })
	_ = os.Unsetenv(providerPrivateHostsEnv)
	cases := []struct {
		name string
		host string
		ip   string
		want bool
	}{
		{name: "public", host: "provider.example", ip: "203.0.113.8", want: true},
		{name: "loopback hostname", host: "localhost", ip: "127.0.0.1", want: true},
		{name: "loopback public hostname", host: "provider.example", ip: "127.0.0.1", want: false},
		{name: "private public hostname", host: "provider.example", ip: "10.0.0.4", want: false},
		{name: "link local", host: "provider.example", ip: "169.254.169.254", want: false},
		{name: "metadata IPv6", host: "provider.example", ip: "fe80::1", want: false},
		{name: "multicast", host: "provider.example", ip: "224.0.0.1", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := providerDestinationAllowed(tc.host, net.ParseIP(tc.ip)); got != tc.want {
				t.Fatalf("allowed=%v, want %v", got, tc.want)
			}
		})
	}
	_ = os.Setenv(providerPrivateHostsEnv, "internal.example")
	if !providerDestinationAllowed("internal.example", net.ParseIP("10.0.0.4")) {
		t.Fatal("explicit private provider host should be allowed")
	}
	if providerDestinationAllowed("other.example", net.ParseIP("10.0.0.4")) {
		t.Fatal("unlisted private provider host should remain blocked")
	}
}

func TestProviderResolvedIPsFiltersDNSResults(t *testing.T) {
	ctx := context.Background()
	ips, err := providerResolvedIPs(ctx, providerStaticResolver{ips: []net.IP{
		net.ParseIP("127.0.0.1"),
		net.ParseIP("203.0.113.9"),
	}}, "provider.example")
	if err != nil {
		t.Fatal(err)
	}
	if len(ips) != 1 || !ips[0].Equal(net.ParseIP("203.0.113.9")) {
		t.Fatalf("ips=%v, want only public address", ips)
	}
}

func TestProviderResolvedIPsRejectsOnlyPrivateDNSResults(t *testing.T) {
	_, err := providerResolvedIPs(context.Background(), providerStaticResolver{ips: []net.IP{
		net.ParseIP("10.0.0.4"),
		net.ParseIP("169.254.169.254"),
	}}, "provider.example")
	if err == nil {
		t.Fatal("private-only DNS result must be rejected")
	}
}

func TestProviderResolvedIPsAllowsExplicitPrivateHost(t *testing.T) {
	old := os.Getenv(providerPrivateHostsEnv)
	t.Cleanup(func() { _ = os.Setenv(providerPrivateHostsEnv, old) })
	_ = os.Setenv(providerPrivateHostsEnv, "internal.example")
	ips, err := providerResolvedIPs(context.Background(), providerStaticResolver{ips: []net.IP{net.ParseIP("10.0.0.4")}}, "internal.example")
	if err != nil || len(ips) != 1 {
		t.Fatalf("ips=%v err=%v", ips, err)
	}
}

func TestDialProviderContextUsesResolvedIP(t *testing.T) {
	var got string
	wantIP := net.ParseIP("203.0.113.10")
	dial := func(_ context.Context, _, address string) (net.Conn, error) {
		got = address
		return nil, errors.New("stop after address capture")
	}
	_, err := dialProviderContext(context.Background(), "tcp", "provider.example:443", providerStaticResolver{ips: []net.IP{wantIP}}, dial)
	if err == nil {
		t.Fatal("dial should return injected error")
	}
	if got != net.JoinHostPort(wantIP.String(), "443") {
		t.Fatalf("dial address=%q, want %q", got, net.JoinHostPort(wantIP.String(), "443"))
	}
}

func TestDialProviderContextRejectsDNSRebindingPrivateOnly(t *testing.T) {
	called := false
	dial := func(context.Context, string, string) (net.Conn, error) {
		called = true
		return nil, nil
	}
	_, err := dialProviderContext(context.Background(), "tcp", "provider.example:443", providerStaticResolver{ips: []net.IP{net.ParseIP("127.0.0.1")}}, dial)
	if err == nil || called {
		t.Fatalf("err=%v called=%v, want rejection before dialing", err, called)
	}
}
