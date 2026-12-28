package cardigann

import (
	"crypto/sha1" //nolint:gosec // SHA-1 is the fingerprint algorithm Cardigann/Jackett's own certificates: block uses, not a security choice of ours.
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"net/http"
	"strings"
)

// normalizeFingerprint lets a definition's certificates: entries be
// written either as Jackett/Prowlarr's bare 40-hex-digit form or with
// colons between bytes (the form a browser's own cert-details page or
// `openssl x509 -fingerprint` prints), matched case-insensitively.
func normalizeFingerprint(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, ":", ""))
}

// verifyCertPins builds a tls.Config.VerifyConnection callback that
// accepts the connection outright when the leaf certificate's SHA-1
// fingerprint is one of fingerprints, and otherwise falls back to the
// normal hostname+chain verification Go's TLS stack would have done
// itself -- so a pin only loosens checking for the specific certificate
// it names, never for the host in general.
func verifyCertPins(fingerprints []string) func(tls.ConnectionState) error {
	wanted := make(map[string]bool, len(fingerprints))
	for _, fp := range fingerprints {
		wanted[normalizeFingerprint(fp)] = true
	}
	return func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) == 0 {
			return x509.CertificateInvalidError{Reason: x509.NotAuthorizedToSign}
		}
		leaf := cs.PeerCertificates[0]
		sum := sha1.Sum(leaf.Raw) //nolint:gosec // see above
		if wanted[hex.EncodeToString(sum[:])] {
			return nil
		}
		intermediates := x509.NewCertPool()
		for _, c := range cs.PeerCertificates[1:] {
			intermediates.AddCert(c)
		}
		_, err := leaf.Verify(x509.VerifyOptions{
			DNSName:       cs.ServerName,
			Intermediates: intermediates,
		})
		return err
	}
}

// applyCertPins makes client accept def's pinned certificates (if any),
// on top of whatever proxy transport it already has. A definition with no
// certificates: block is left untouched, so every other indexer's client
// keeps Go's normal, strict TLS verification.
func applyCertPins(client *http.Client, def *Definition) {
	if len(def.Certificates) == 0 {
		return
	}
	t, ok := client.Transport.(*http.Transport)
	if !ok {
		if t2, ok2 := http.DefaultTransport.(*http.Transport); ok2 {
			t = t2.Clone()
		} else {
			t = &http.Transport{}
		}
	} else {
		t = t.Clone()
	}
	t.TLSClientConfig = &tls.Config{
		InsecureSkipVerify: true, //nolint:gosec // VerifyConnection below redoes real verification for anything not pinned.
		VerifyConnection:   verifyCertPins(def.Certificates),
	}
	client.Transport = t
}
