package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"
)

// The site's crypto declaration (draft-nadaud-crypto-declaration): a JSON
// document at /.well-known/crypto-declaration.json, signed in full by an
// Ed25519 key and an ML-DSA-65 key (both required), the keys bound to the
// host by a TXT record _crypto-declaration.<host> in a DNSSEC-signed zone.
// The same checks as sablier check-declaration (Section 7 of the draft).
const (
	declLabel = "crypto-declaration/1"
	declPath  = "/.well-known/crypto-declaration.json"
)

// Declaration is what the page says of it.
type Declaration struct {
	Outcome     string         `json:"resultat"` // absente, valide, valide-non-liee, invalide
	Reason      string         `json:"raison,omitempty"`
	Fingerprint string         `json:"empreinte,omitempty"`
	DeclaredBy  string         `json:"par,omitempty"`
	DeclaredOn  string         `json:"le,omitempty"`
	SignedAt    string         `json:"signee,omitempty"`
	Data        int            `json:"donnees,omitempty"`
	Deadlines   map[string]any `json:"echeances,omitempty"`
}

var signedAtForm = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$`)

func declaration(ctx context.Context, host string) *Declaration {
	doc, err := fetchSmall(ctx, "https://"+host+declPath)
	if err != nil {
		return &Declaration{Outcome: "absente"}
	}
	sig, err := fetchSmall(ctx, "https://"+host+declPath+".sig")
	if err != nil {
		return &Declaration{Outcome: "invalide", Reason: "le document est publié, mais pas sa signature (" + declPath + ".sig)"}
	}
	txt, ad, _ := doh(ctx, "_crypto-declaration."+host, "TXT")
	return verifyDeclaration(doc, sig, host, txt, ad)
}

// verifyDeclaration takes the two files, the TXT strings found and whether a
// validating resolver vouched for them.
func verifyDeclaration(docJSON, sigJSON []byte, host string, txt []string, validated bool) *Declaration {
	fail := func(reason string) *Declaration { return &Declaration{Outcome: "invalide", Reason: reason} }
	doc, err := decodeObject(docJSON)
	if err != nil {
		return fail("le document n'est pas un objet JSON lisible")
	}
	sig, err := decodeObject(sigJSON)
	if err != nil {
		return fail("la signature n'est pas un objet JSON lisible")
	}
	if fmt.Sprint(doc["version"]) != "1" || fmt.Sprint(sig["version"]) != "1" {
		return fail("version inconnue (seule la version 1 existe)")
	}
	d := &Declaration{}
	for name, kind := range map[string]string{"host": "string", "declared_by": "string", "declared_on": "string", "deadlines": "object", "default_lifetime_years": "integer", "data": "array", "keys": "object"} {
		if !hasKind(doc[name], kind) {
			return fail("membre « " + name + " » absent ou mal formé")
		}
	}
	if doc["host"] != host {
		return fail("le document déclare « " + fmt.Sprint(doc["host"]) + " », pas " + host)
	}
	d.DeclaredBy, _ = doc["declared_by"].(string)
	d.DeclaredOn, _ = doc["declared_on"].(string)
	if l, ok := doc["data"].([]any); ok {
		d.Data = len(l)
	}
	d.Deadlines, _ = doc["deadlines"].(map[string]any)

	keys, _ := doc["keys"].(map[string]any)
	edKey, err1 := base64.StdEncoding.DecodeString(fmt.Sprint(keys["ed25519"]))
	pqRaw, err2 := base64.StdEncoding.DecodeString(fmt.Sprint(keys["ml-dsa-65"]))
	if err1 != nil || err2 != nil || len(edKey) != ed25519.PublicKeySize {
		return fail("les clés publiques ne sont pas une clé Ed25519 et une clé ML-DSA-65")
	}
	pqKey, err := mldsa.NewPublicKey(mldsa.MLDSA65(), pqRaw)
	if err != nil {
		return fail("la clé ML-DSA-65 n'est pas une clé ML-DSA-65")
	}
	canonicalKeys, err := jcs(doc["keys"])
	if err != nil {
		return fail("les clés ne se mettent pas en forme canonique (JCS)")
	}
	fp := sha256.Sum256([]byte(canonicalKeys))
	d.Fingerprint = hex.EncodeToString(fp[:])

	signedAt, _ := sig["signed_at"].(string)
	sigs, _ := sig["signatures"].(map[string]any)
	edSig, err1 := base64.StdEncoding.DecodeString(fmt.Sprint(sigs["ed25519"]))
	pqSig, err2 := base64.StdEncoding.DecodeString(fmt.Sprint(sigs["ml-dsa-65"]))
	if !signedAtForm.MatchString(signedAt) || err1 != nil || len(edSig) != ed25519.SignatureSize || err2 != nil || len(pqSig) == 0 {
		return fail("la signature est mal formée")
	}
	d.SignedAt = signedAt
	canonical, err := jcs(map[string]any(doc))
	if err != nil {
		return fail("le document ne se met pas en forme canonique (JCS)")
	}
	digest := sha256.Sum256([]byte(canonical))
	message := append([]byte(declLabel+"\n"+signedAt+"\n"), digest[:]...)
	if !ed25519.Verify(ed25519.PublicKey(edKey), message, edSig) {
		return fail("la signature Ed25519 ne correspond pas au document")
	}
	if mldsa.Verify(pqKey, message, pqSig, &mldsa.Options{Context: declLabel}) != nil {
		return fail("la signature ML-DSA-65 ne correspond pas au document")
	}

	record := "v=cd1; fp=" + d.Fingerprint
	named, others := false, false
	for _, t := range txt {
		t = strings.TrimSpace(t)
		named = named || t == record
		others = others || strings.HasPrefix(t, "v=cd1;")
	}
	switch {
	case validated && others && !named:
		d.Outcome, d.Reason = "invalide", "le DNS signé lie d'autres clés à ce nom"
	case validated && named:
		d.Outcome = "valide"
	case named:
		d.Outcome, d.Reason = "valide-non-liee", "l'enregistrement DNS existe, mais la zone n'est pas signée par DNSSEC"
	default:
		d.Outcome, d.Reason = "valide-non-liee", "aucun enregistrement _crypto-declaration ne lie les clés au nom"
	}
	return d
}

func fetchSmall(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client(ctx).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s : %d", url, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 256<<10))
}

// decodeObject keeps numbers as written (json.Number), so that JCS writes
// them back the same way.
func decodeObject(b []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v map[string]any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if v == nil {
		return nil, errors.New("not an object")
	}
	return v, nil
}

func hasKind(v any, kind string) bool {
	switch kind {
	case "string":
		_, ok := v.(string)
		return ok
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "integer":
		n, ok := v.(json.Number)
		_, err := n.Int64()
		return ok && err == nil
	}
	return false
}

// jcs is the JSON Canonicalization Scheme (RFC 8785) for what a declaration
// holds: objects with their names in UTF-16 order, strings escaped as
// ECMAScript does, integers. A float is refused, as Sablier refuses it.
func jcs(v any) (string, error) {
	switch x := v.(type) {
	case map[string]any:
		names := make([]string, 0, len(x))
		for k := range x {
			names = append(names, k)
		}
		sort.Slice(names, func(i, j int) bool { return utf16Less(names[i], names[j]) })
		parts := make([]string, 0, len(names))
		for _, k := range names {
			s, err := jcs(x[k])
			if err != nil {
				return "", err
			}
			parts = append(parts, jcsString(k)+":"+s)
		}
		return "{" + strings.Join(parts, ",") + "}", nil
	case []any:
		parts := make([]string, 0, len(x))
		for _, e := range x {
			s, err := jcs(e)
			if err != nil {
				return "", err
			}
			parts = append(parts, s)
		}
		return "[" + strings.Join(parts, ",") + "]", nil
	case string:
		return jcsString(x), nil
	case json.Number:
		if _, err := x.Int64(); err != nil {
			return "", errors.New("JCS: only integers")
		}
		return x.String(), nil
	case bool:
		if x {
			return "true", nil
		}
		return "false", nil
	case nil:
		return "null", nil
	}
	return "", fmt.Errorf("JCS: %T", v)
}

func utf16Less(a, b string) bool {
	ua, ub := utf16.Encode([]rune(a)), utf16.Encode([]rune(b))
	for i := 0; i < len(ua) && i < len(ub); i++ {
		if ua[i] != ub[i] {
			return ua[i] < ub[i]
		}
	}
	return len(ua) < len(ub)
}

func jcsString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"':
			b.WriteString(`\"`)
		case c == '\\':
			b.WriteString(`\\`)
		case c == 0x08:
			b.WriteString(`\b`)
		case c == 0x09:
			b.WriteString(`\t`)
		case c == 0x0A:
			b.WriteString(`\n`)
		case c == 0x0C:
			b.WriteString(`\f`)
		case c == 0x0D:
			b.WriteString(`\r`)
		case c < 0x20:
			fmt.Fprintf(&b, `\u%04x`, c)
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}
