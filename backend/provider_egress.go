package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

// providerIPResolver is deliberately injectable so destination policy can be
// tested without relying on the host resolver or making an outbound request.
type providerIPResolver interface {
	LookupIP(context.Context, string, string) ([]net.IP, error)
}

type providerDialContext func(context.Context, string, string) (net.Conn, error)

const providerPrivateHostsEnv = "TN_PROVIDER_EGRESS_PRIVATE_HOSTS"

func providerLocalHost(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// providerPrivateHostAllowed is an exact-host allowlist. It is intentionally
// not a wildcard or a global private-network switch: a deployment must name a
// split-horizon/private provider explicitly before it may receive private
// resolved addresses. Localhost remains the separate, fixture-only exception.
func providerPrivateHostAllowed(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if host == "" || providerLocalHost(host) {
		return false
	}
	for _, configured := range strings.Split(os.Getenv(providerPrivateHostsEnv), ",") {
		configured = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(configured)), ".")
		if configured != "" && configured == host {
			return true
		}
	}
	return false
}

func providerSharedIPv4(ip net.IP) bool {
	ip = ip.To4()
	return ip != nil && ip[0] == 100 && ip[1] >= 64 && ip[1] <= 127
}

func providerDestinationAllowed(host string, ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return false
	}
	if ip.IsLoopback() {
		return providerLocalHost(host)
	}
	if providerSharedIPv4(ip) || ip.IsPrivate() {
		return providerPrivateHostAllowed(host)
	}
	return true
}

func providerResolvedIPs(ctx context.Context, resolver providerIPResolver, host string) ([]net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		if !providerDestinationAllowed(host, ip) {
			return nil, errors.New("provider endpoint resolves to a prohibited destination")
		}
		return []net.IP{ip}, nil
	}
	if resolver == nil {
		return nil, errors.New("provider endpoint resolver is unavailable")
	}
	resolved, err := resolver.LookupIP(ctx, "ip", host)
	if err != nil {
		return nil, fmt.Errorf("resolve provider endpoint: %w", err)
	}
	allowed := make([]net.IP, 0, len(resolved))
	seen := map[string]struct{}{}
	for _, ip := range resolved {
		if !providerDestinationAllowed(host, ip) {
			continue
		}
		key := ip.String()
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		allowed = append(allowed, ip)
	}
	if len(allowed) == 0 {
		return nil, errors.New("provider endpoint resolves only to a prohibited destination")
	}
	return allowed, nil
}

// dialProviderContext resolves and filters on every new connection, then dials
// the selected IP literal rather than the hostname. This closes the lookup /
// connect DNS-rebinding window while preserving the original hostname for TLS
// SNI and HTTP Host handling in net/http.
func dialProviderContext(ctx context.Context, network, address string, resolver providerIPResolver, dial providerDialContext) (net.Conn, error) {
	if network != "tcp" && network != "tcp4" && network != "tcp6" {
		return nil, errors.New("provider endpoint network is not allowed")
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || port == "" || strings.Contains(host, "%") {
		return nil, errors.New("provider endpoint address is invalid")
	}
	ips, err := providerResolvedIPs(ctx, resolver, host)
	if err != nil {
		return nil, err
	}
	var lastErr error
	for _, ip := range ips {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		conn, dialErr := dial(ctx, network, net.JoinHostPort(ip.String(), port))
		if dialErr == nil {
			return conn, nil
		}
		lastErr = dialErr
	}
	if lastErr == nil {
		lastErr = errors.New("no provider destination was reachable")
	}
	return nil, lastErr
}

func providerTransport(resolver providerIPResolver) http.RoundTripper {
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		// Tests and embedding applications may intentionally install a
		// RoundTripper that never opens a socket. Preserve that contract; there
		// is no destination to guard when the transport itself owns the request.
		return http.DefaultTransport
	}
	transport := base.Clone()
	// An environment proxy would receive the original hostname and bypass the
	// destination check above. Provider egress is direct by design.
	transport.Proxy = nil
	dialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		return dialProviderContext(ctx, network, address, resolver, dialer.DialContext)
	}
	return transport
}

func newProviderHTTPClient(resolver providerIPResolver) *http.Client {
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: providerTransport(resolver),
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func client() *http.Client {
	return newProviderHTTPClient(net.DefaultResolver)
}
