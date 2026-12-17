package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// A name typed by a stranger decides where this service connects: it must
// never reach anything but the public Internet. Every connection goes through
// guard, which refuses an address that is not public at the moment of
// connecting (after resolution, so a name that resolves to 10.0.0.1 is
// refused too). The pod's NetworkPolicy says the same a second time.
var errNotPublic = errors.New("adresse non publique")

var special = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("2001:db8::/32"),
}

func public(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() || !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() {
		return false
	}
	for _, p := range special {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

func guard(network, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	a, err := netip.ParseAddr(host)
	if err != nil || !public(a) {
		return errNotPublic
	}
	return nil
}

// dialer connects to public addresses only, resolved by doh rather than by
// the cluster's resolver.
var dialer = &net.Dialer{Timeout: 8 * time.Second, Control: guard}

// dialPublic resolves host through DoH and connects to the first public
// address that answers.
func dialPublic(ctx context.Context, host, port string) (net.Conn, string, error) {
	var addrs []string
	for _, t := range []string{"A", "AAAA"} {
		a, _, err := doh(ctx, host, t)
		if err == nil {
			addrs = append(addrs, a...)
		}
	}
	if len(addrs) == 0 {
		return nil, "", fmt.Errorf("%s : aucune adresse", host)
	}
	var last error = errNotPublic
	for _, a := range addrs {
		ip, err := netip.ParseAddr(a)
		if err != nil || !public(ip) {
			continue
		}
		c, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), port))
		if err == nil {
			return c, ip.String(), nil
		}
		last = err
	}
	return nil, "", last
}

// The names are asked of Cloudflare's validating resolver, over HTTPS, by
// name: the answer says whether DNSSEC held (AD), which the cluster's own
// resolver does not. Only this one name goes through the cluster's resolver.
const dohURL = "https://cloudflare-dns.com/dns-query"

var dohClient = &http.Client{
	Timeout: 8 * time.Second,
	Transport: &http.Transport{
		DialContext:       (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
		ForceAttemptHTTP2: true,
	},
}

type dohAnswer struct {
	Status int  `json:"Status"`
	AD     bool `json:"AD"`
	Answer []struct {
		Type int    `json:"type"`
		Data string `json:"data"`
	} `json:"Answer"`
}

var rrType = map[string]int{"A": 1, "MX": 15, "TXT": 16, "AAAA": 28, "DS": 43, "TLSA": 52}

// doh returns the records of that type (TXT unquoted and joined), and whether
// the answer was authenticated by DNSSEC.
func doh(ctx context.Context, name, typ string) ([]string, bool, error) {
	q := url.Values{"name": {name}, "type": {typ}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dohURL+"?"+q.Encode(), nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Accept", "application/dns-json")
	resp, err := dohClient.Do(req)
	if err != nil {
		return nil, false, err
	}
	defer resp.Body.Close()
	var a dohAnswer
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&a); err != nil {
		return nil, false, err
	}
	if a.Status != 0 && a.Status != 3 { // NOERROR, NXDOMAIN
		return nil, false, fmt.Errorf("%s %s : réponse DNS %d", name, typ, a.Status)
	}
	var out []string
	for _, r := range a.Answer {
		if r.Type != rrType[typ] {
			continue
		}
		d := r.Data
		if typ == "TXT" {
			d = unquote(d)
		}
		out = append(out, d)
	}
	return out, a.AD, nil
}

// unquote joins the strings of a TXT record: "v=spf1 " "-all" → v=spf1 -all.
func unquote(s string) string {
	if !strings.Contains(s, `"`) {
		return s
	}
	var b strings.Builder
	in := false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && in && i+1 < len(s):
			i++
			b.WriteByte(s[i])
		case c == '"':
			in = !in
		case in:
			b.WriteByte(c)
		}
	}
	return b.String()
}
