package service

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type ipLookup func(ctx context.Context, host string) ([]net.IP, error)

func defaultLookup(ctx context.Context, host string) ([]net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		return []net.IP{ip}, nil
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	out := make([]net.IP, 0, len(addrs))
	for _, addr := range addrs {
		out = append(out, addr.IP)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: host did not resolve", ErrInvalid)
	}
	return out, nil
}

func newDebugHTTPClient(proxy *url.URL, lookup ipLookup) *http.Client {
	if lookup == nil {
		lookup = defaultLookup
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := lookup(ctx, host)
			if err != nil {
				return nil, err
			}
			if err := validateResolvedIPs(ips); err != nil {
				return nil, err
			}
			var last error
			for _, ip := range ips {
				conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if dialErr == nil {
					return conn, nil
				}
				last = dialErr
			}
			if last == nil {
				last = fmt.Errorf("%w: no dialable address", ErrInvalid)
			}
			return nil, last
		},
	}
	client := &http.Client{Timeout: 10 * time.Second, Transport: transport}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if !sameProxy(req.URL, proxy) {
			return fmt.Errorf("%w: redirect left the kong proxy", ErrInvalid)
		}
		if err := validateProxyURL(req.Context(), req.URL, lookup); err != nil {
			return err
		}
		if len(via) >= 2 {
			return fmt.Errorf("%w: too many redirects", ErrInvalid)
		}
		return nil
	}
	return client
}

func sameOrigin(target, base *url.URL) bool {
	if target == nil || base == nil {
		return false
	}
	return strings.EqualFold(target.Scheme, base.Scheme) && strings.EqualFold(target.Host, base.Host)
}

func newPinnedHTTPClient(origin *url.URL, lookup ipLookup) *http.Client {
	if lookup == nil {
		lookup = defaultLookup
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := lookup(ctx, host)
			if err != nil {
				return nil, err
			}
			if err := validateResolvedIPs(ips); err != nil {
				return nil, err
			}
			var last error
			for _, ip := range ips {
				conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if dialErr == nil {
					return conn, nil
				}
				last = dialErr
			}
			if last == nil {
				last = fmt.Errorf("%w: no dialable address", ErrInvalid)
			}
			return nil, last
		},
	}
	client := &http.Client{Timeout: 10 * time.Second, Transport: transport}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if !sameOrigin(req.URL, origin) {
			return fmt.Errorf("%w: redirect left the stored MCP upstream", ErrInvalid)
		}
		if err := validateProxyURL(req.Context(), req.URL, lookup); err != nil {
			return err
		}
		if len(via) >= 2 {
			return fmt.Errorf("%w: too many redirects", ErrInvalid)
		}
		return nil
	}
	return client
}

func validateProxyURL(ctx context.Context, target *url.URL, lookup ipLookup) error {
	if target == nil {
		return fmt.Errorf("%w: kong proxy url is required", ErrInvalid)
	}
	host := target.Hostname()
	if host == "" {
		return fmt.Errorf("%w: kong proxy host is required", ErrInvalid)
	}
	if lookup == nil {
		lookup = defaultLookup
	}
	ips, err := lookup(ctx, host)
	if err != nil {
		return err
	}
	return validateResolvedIPs(ips)
}

func validateResolvedIPs(ips []net.IP) error {
	if len(ips) == 0 {
		return fmt.Errorf("%w: host did not resolve", ErrInvalid)
	}
	for _, ip := range ips {
		if err := validateDebugIP(ip); err != nil {
			return err
		}
	}
	return nil
}

func validateDebugIP(ip net.IP) error {
	if ip == nil {
		return fmt.Errorf("%w: invalid address", ErrInvalid)
	}
	if ip4 := ip.To4(); ip4 != nil {
		ip = ip4
	}
	if ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return fmt.Errorf("%w: proxy resolved to a disallowed address", ErrInvalid)
	}
	if ip.Equal(net.ParseIP("169.254.169.254")) || strings.HasPrefix(ip.String(), "169.254.") {
		return fmt.Errorf("%w: proxy resolved to a disallowed address", ErrInvalid)
	}
	return nil
}
