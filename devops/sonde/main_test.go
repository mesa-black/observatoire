package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"testing"
)

// What a reader types becomes a domain, or is refused with a reason.
func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"Example.FR":                      "example.fr",
		"https://www.example.fr/page?x=1": "example.fr",
		"contact@sub.example.fr":          "sub.example.fr",
		"example.fr.":                     "example.fr",
		"example.fr:8443":                 "example.fr",
	} {
		if got, err := normalize(in); err != nil || got != want {
			t.Errorf("normalize(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "localhost", "10.0.0.1", "exa mple.fr", "évreux.fr", "-a.fr", strings.Repeat("a", 64) + ".fr"} {
		if _, err := normalize(bad); err == nil {
			t.Errorf("normalize(%q) accepted", bad)
		}
	}
}

// A stranger's name must never lead inside: private, loopback, link-local,
// the cloud's metadata address, documentation and shared ranges.
func TestOnlyPublicAddresses(t *testing.T) {
	for _, a := range []string{"10.1.2.3", "172.16.0.1", "192.168.1.1", "127.0.0.1", "169.254.169.254", "100.64.0.1", "0.0.0.0", "::1", "fe80::1", "fd00::1", "::ffff:10.0.0.1", "198.51.100.7", "2001:db8::1"} {
		if public(netip.MustParseAddr(a)) {
			t.Errorf("%s counted as public", a)
		}
	}
	for _, a := range []string{"1.1.1.1", "164.132.255.21", "2606:4700::1111"} {
		if !public(netip.MustParseAddr(a)) {
			t.Errorf("%s counted as not public", a)
		}
	}
	if guard("tcp", "10.0.0.1:443", nil) == nil {
		t.Error("the dialer's guard let a private address through")
	}
}

func TestMailRecords(t *testing.T) {
	if got := dmarc([]string{"v=DMARC1; p=reject; rua=mailto:x@example.fr"}); got != "reject" {
		t.Errorf("dmarc: %q", got)
	}
	if got := dmarc([]string{"v=DMARC1; p=reject", "v=DMARC1; p=none"}); got != "plusieurs" {
		t.Errorf("two DMARC records amount to none: %q", got)
	}
	if got := dmarc([]string{"google-site-verification=x"}); got != "" {
		t.Errorf("no DMARC: %q", got)
	}
	if got := spf([]string{"v=spf1 include:_spf.example.fr ~all", "other"}); got != "~all" {
		t.Errorf("spf: %q", got)
	}
	if got := policyMode("version: STSv1\r\nmode: enforce\r\nmx: mx.example.fr\r\n"); got != "enforce" {
		t.Errorf("mta-sts: %q", got)
	}
	if got := unquote(`"v=spf1 " "-all"`); got != "v=spf1 -all" {
		t.Errorf("unquote: %q", got)
	}
}

// The service refuses what is not a domain before measuring anything, and
// answers the probe's result as JSON.
func TestHandler(t *testing.T) {
	h := handler(func(_ context.Context, d string) Result { return Result{Domain: d} })
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sonde?domaine=10.0.0.1", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("an address was measured: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sonde?domaine=https://www.Example.fr/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"domaine":"example.fr"`) {
		t.Fatalf("answer: %d %s", rec.Code, rec.Body.String())
	}
}

// The Observatoire's own declaration, as published on 17 December 2026: both
// signatures hold, and with its DNS record, validated, it is bound.
func TestDeclaration(t *testing.T) {
	doc, _ := os.ReadFile("testdata/observatoire.json")
	sig, _ := os.ReadFile("testdata/observatoire.json.sig")
	record := "v=cd1; fp=8c5641f1b1932a16c59daabd42b0060c4e8ff697ec668584132ef882b7ade3cf"
	if d := verifyDeclaration(doc, sig, "observatoire.mesa.black", []string{record}, true); d.Outcome != "valide" || "v=cd1; fp="+d.Fingerprint != record {
		t.Fatalf("published declaration: %+v", d)
	}
	if d := verifyDeclaration(doc, sig, "observatoire.mesa.black", nil, false); d.Outcome != "valide-non-liee" {
		t.Fatalf("without DNS: %+v", d)
	}
	if d := verifyDeclaration(doc, sig, "evil.example", []string{record}, true); d.Outcome != "invalide" {
		t.Fatalf("another host: %+v", d)
	}
	changed := bytes.Replace(doc, []byte("\"default_lifetime_years\": 3"), []byte("\"default_lifetime_years\": 4"), 1)
	if bytes.Equal(changed, doc) {
		t.Fatal("the test did not change the document")
	}
	if d := verifyDeclaration(changed, sig, "observatoire.mesa.black", []string{record}, true); d.Outcome != "invalide" || !strings.Contains(d.Reason, "Ed25519") {
		t.Fatalf("a changed document: %+v", d)
	}
	if d := verifyDeclaration(doc, sig, "observatoire.mesa.black", []string{"v=cd1; fp=00"}, true); d.Outcome != "invalide" {
		t.Fatalf("other keys in the signed DNS: %+v", d)
	}
}
