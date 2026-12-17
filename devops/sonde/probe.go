package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Result is what the page shows: the front door (the web host), and how the
// domain's mail travels. The same measurements as a relevé, for one domain.
type Result struct {
	Domain      string       `json:"domaine"`
	Host        string       `json:"hote"`
	At          string       `json:"mesure"`
	Door        Door         `json:"porte"`
	Mail        Mail         `json:"courrier"`
	Declaration *Declaration `json:"declaration,omitempty"`
	Problems    []string     `json:"problemes,omitempty"`
}

type Door struct {
	Reachable bool     `json:"joignable"`
	Hybrid    bool     `json:"hybride"`
	Group     string   `json:"groupe,omitempty"`
	Versions  []string `json:"tls,omitempty"`
	Cert      *Cert    `json:"certificat,omitempty"`
	HSTS      string   `json:"hsts"`
	Network   *Network `json:"reseau,omitempty"`
}

type Cert struct {
	Key    string `json:"cle"`
	Issuer string `json:"emetteur"`
	Until  string `json:"jusqu"`
	Days   int    `json:"jours"`
	Valid  bool   `json:"valide"`
}

type Network struct {
	IP      string `json:"ip"`
	ASN     string `json:"asn,omitempty"`
	Name    string `json:"nom,omitempty"`
	Country string `json:"pays,omitempty"`
}

type Mail struct {
	MX     []string `json:"mx"`
	MTASTS string   `json:"mtasts"` // enforce, testing, none; empty when there is no policy
	TLSRPT bool     `json:"tlsrpt"`
	DANE   bool     `json:"dane"`
	DNSSEC bool     `json:"dnssec"`
	DMARC  string   `json:"dmarc"` // reject, quarantine, none, plusieurs (two records: none counts); empty when absent
	SPF    string   `json:"spf"`   // the final qualifier: -all, ~all, ?all, +all; empty when absent
}

var label = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// normalize takes what a reader typed (a URL, an address, a name with a dot
// at the end) and returns the domain, or why it is not one. Non-ASCII names
// are asked in their xn-- form: converting them would need a library, and a
// lookalike name should be seen for what it is.
func normalize(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.LastIndex(s, "@"); i >= 0 {
		s = s[i+1:]
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	s = strings.TrimSuffix(s, ".")
	s = strings.TrimPrefix(s, "www.")
	if s == "" || len(s) > 253 {
		return "", errors.New("nom vide ou trop long")
	}
	labels := strings.Split(s, ".")
	if len(labels) < 2 {
		return "", errors.New("un nom de domaine a au moins un point")
	}
	for _, l := range labels {
		if !label.MatchString(l) {
			return "", fmt.Errorf("« %s » n'est pas un nom de domaine (lettres, chiffres, tirets ; un nom accentué s'écrit sous sa forme xn--)", s)
		}
	}
	if net.ParseIP(s) != nil {
		return "", errors.New("une adresse IP n'est pas un domaine")
	}
	return s, nil
}

// Probe measures a domain: the web door at the domain, or at www. when the
// domain itself does not answer on 443, and the domain's mail.
func Probe(ctx context.Context, domain string) Result {
	r := Result{Domain: domain, At: time.Now().UTC().Format(time.RFC3339)}
	var wg sync.WaitGroup
	var mu sync.Mutex
	problem := func(p string) { mu.Lock(); r.Problems = append(r.Problems, p); mu.Unlock() }
	wg.Add(2)
	go func() {
		defer wg.Done()
		for _, h := range []string{domain, "www." + domain} {
			if d, ok := door(ctx, h, problem); ok {
				r.Host, r.Door = h, d
				r.Declaration = declaration(ctx, h)
				return
			}
		}
		r.Host = domain
	}()
	go func() {
		defer wg.Done()
		r.Mail = mail(ctx, domain, problem)
	}()
	wg.Wait()
	sort.Strings(r.Problems)
	return r
}

func door(ctx context.Context, host string, problem func(string)) (Door, bool) {
	var d Door
	// The default handshake, verified as a browser would.
	cs, ip, err := handshake(ctx, host, &tls.Config{ServerName: host})
	if err != nil {
		var verr *tls.CertificateVerificationError
		if !errors.As(err, &verr) {
			return d, false
		}
		// Reachable, but with a certificate no browser accepts: read it anyway.
		cs, ip, err = handshake(ctx, host, &tls.Config{ServerName: host, InsecureSkipVerify: true})
		if err != nil {
			return d, false
		}
		problem(fmt.Sprintf("%s : certificat refusé (%v)", host, verr.Err))
	}
	d.Reachable = true
	d.Group = cs.CurveID.String()
	if len(cs.PeerCertificates) > 0 {
		c := cs.PeerCertificates[0]
		d.Cert = &Cert{Key: keyKind(c), Issuer: issuer(c), Until: c.NotAfter.UTC().Format("2006-01-02"),
			Days: int(time.Until(c.NotAfter).Hours() / 24), Valid: len(cs.VerifiedChains) > 0}
	}
	// The hybrid offered alone: accepted, or not.
	if hs, _, err := handshake(ctx, host, &tls.Config{ServerName: host, InsecureSkipVerify: true, MinVersion: tls.VersionTLS13,
		CurvePreferences: []tls.CurveID{tls.X25519MLKEM768}}); err == nil && hs.CurveID == tls.X25519MLKEM768 {
		d.Hybrid = true
	}
	// Each version alone.
	for _, v := range []uint16{tls.VersionTLS13, tls.VersionTLS12, tls.VersionTLS11, tls.VersionTLS10} {
		if _, _, err := handshake(ctx, host, &tls.Config{ServerName: host, InsecureSkipVerify: true, MinVersion: v, MaxVersion: v}); err == nil {
			d.Versions = append(d.Versions, strings.TrimPrefix(tls.VersionName(v), "TLS "))
		}
	}
	d.HSTS = hsts(ctx, host)
	d.Network = network(ctx, ip)
	return d, true
}

func handshake(ctx context.Context, host string, cfg *tls.Config) (tls.ConnectionState, string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	raw, ip, err := dialPublic(ctx, host, "443")
	if err != nil {
		return tls.ConnectionState{}, "", err
	}
	defer raw.Close()
	_ = raw.SetDeadline(time.Now().Add(10 * time.Second))
	c := tls.Client(raw, cfg)
	if err := c.HandshakeContext(ctx); err != nil {
		return tls.ConnectionState{}, ip, err
	}
	return c.ConnectionState(), ip, nil
}

func keyKind(c *x509.Certificate) string {
	switch k := c.PublicKey.(type) {
	case *rsa.PublicKey:
		return fmt.Sprintf("RSA %d", k.N.BitLen())
	case *ecdsa.PublicKey:
		return "ECDSA " + k.Curve.Params().Name
	case ed25519.PublicKey:
		return "Ed25519"
	}
	return c.PublicKeyAlgorithm.String()
}

func issuer(c *x509.Certificate) string {
	if len(c.Issuer.Organization) > 0 {
		return c.Issuer.Organization[0]
	}
	return c.Issuer.CommonName
}

// client reaches public addresses only, follows no redirect, and reads little.
func client(ctx context.Context) *http.Client {
	return &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
				h, p, err := net.SplitHostPort(addr)
				if err != nil {
					return nil, err
				}
				c, _, err := dialPublic(ctx, h, p)
				return c, err
			},
			TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
			MaxResponseHeaderBytes: 64 << 10,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// hsts reads the header on the home page's first answer, redirect or not.
func hsts(ctx context.Context, host string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+host+"/", nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", "observatoire-pq (https://observatoire.mesa.black/tester)")
	resp, err := client(ctx).Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	return resp.Header.Get("Strict-Transport-Security")
}

// network names who answers at that address: its AS, from Team Cymru's
// public database (the relevés' source).
func network(ctx context.Context, ip string) *Network {
	n := &Network{IP: ip}
	a := net.ParseIP(ip)
	if a == nil {
		return n
	}
	var name string
	if v4 := a.To4(); v4 != nil {
		name = fmt.Sprintf("%d.%d.%d.%d.origin.asn.cymru.com", v4[3], v4[2], v4[1], v4[0])
	} else {
		var b strings.Builder
		for i := len(a) - 1; i >= 0; i-- {
			fmt.Fprintf(&b, "%x.%x.", a[i]&0xf, a[i]>>4)
		}
		name = b.String() + "origin6.asn.cymru.com"
	}
	if txt, _, err := doh(ctx, name, "TXT"); err == nil && len(txt) > 0 {
		f := strings.Split(txt[0], "|")
		if len(f) >= 3 {
			n.ASN = strings.Fields(strings.TrimSpace(f[0]))[0]
			n.Country = strings.TrimSpace(f[2])
		}
	}
	if n.ASN != "" {
		if txt, _, err := doh(ctx, "AS"+n.ASN+".asn.cymru.com", "TXT"); err == nil && len(txt) > 0 {
			f := strings.Split(txt[0], "|")
			n.Name = strings.TrimSpace(f[len(f)-1])
		}
	}
	return n
}

func mail(ctx context.Context, domain string, problem func(string)) Mail {
	m := Mail{MX: []string{}}
	if recs, _, err := doh(ctx, domain, "MX"); err == nil {
		best := -1
		for _, rec := range recs {
			f := strings.Fields(rec)
			if len(f) != 2 {
				continue
			}
			pref, _ := strconv.Atoi(f[0])
			h := strings.TrimSuffix(f[1], ".")
			if h == "" { // null MX: this domain receives no mail
				continue
			}
			switch {
			case best < 0 || pref < best:
				best, m.MX = pref, []string{h}
			case pref == best:
				m.MX = append(m.MX, h)
			}
		}
		sort.Strings(m.MX)
	} else {
		problem("MX : " + err.Error())
	}
	if recs, ad, err := doh(ctx, domain, "DS"); err == nil {
		m.DNSSEC = ad && len(recs) > 0
	}
	if len(m.MX) > 0 {
		if recs, ad, err := doh(ctx, "_25._tcp."+m.MX[0], "TLSA"); err == nil {
			m.DANE = ad && len(recs) > 0
		}
	}
	if recs, _, err := doh(ctx, "_mta-sts."+domain, "TXT"); err == nil && hasPrefix(recs, "v=STSv1") {
		m.MTASTS = mtasts(ctx, domain)
	}
	if recs, _, err := doh(ctx, "_smtp._tls."+domain, "TXT"); err == nil {
		m.TLSRPT = hasPrefix(recs, "v=TLSRPTv1")
	}
	if recs, _, err := doh(ctx, "_dmarc."+domain, "TXT"); err == nil {
		m.DMARC = dmarc(recs)
	}
	if recs, _, err := doh(ctx, domain, "TXT"); err == nil {
		m.SPF = spf(recs)
	}
	return m
}

func hasPrefix(recs []string, p string) bool {
	for _, r := range recs {
		if strings.HasPrefix(strings.ToLower(r), strings.ToLower(p)) {
			return true
		}
	}
	return false
}

// mtasts reads the policy's mode; "none" when the record exists but the
// policy cannot be read, as a sender would then do without it.
func mtasts(ctx context.Context, domain string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://mta-sts."+domain+"/.well-known/mta-sts.txt", nil)
	if err != nil {
		return "none"
	}
	resp, err := client(ctx).Do(req)
	if err != nil {
		return "none"
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "none"
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return policyMode(string(body))
}

func policyMode(body string) string {
	for _, l := range strings.Split(body, "\n") {
		k, v, ok := strings.Cut(l, ":")
		if ok && strings.TrimSpace(strings.ToLower(k)) == "mode" {
			switch v = strings.ToLower(strings.TrimSpace(v)); v {
			case "enforce", "testing", "none":
				return v
			}
		}
	}
	return "none"
}

// dmarc: the policy of the one record; two records amount to none (RFC 7489).
func dmarc(recs []string) string {
	var found []string
	for _, r := range recs {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(r)), "v=dmarc1") {
			found = append(found, r)
		}
	}
	switch len(found) {
	case 0:
		return ""
	case 1:
	default:
		return "plusieurs"
	}
	for _, part := range strings.Split(found[0], ";") {
		k, v, ok := strings.Cut(part, "=")
		if ok && strings.TrimSpace(strings.ToLower(k)) == "p" {
			return strings.ToLower(strings.TrimSpace(v))
		}
	}
	return "none"
}

// spf: the qualifier of the final all, which says what to do with a sender
// the record does not list.
func spf(recs []string) string {
	for _, r := range recs {
		f := strings.Fields(strings.ToLower(r))
		if len(f) == 0 || f[0] != "v=spf1" {
			continue
		}
		for _, t := range f[1:] {
			switch t {
			case "all", "+all":
				return "+all"
			case "-all", "~all", "?all":
				return t
			}
		}
		return "sans all"
	}
	return ""
}
