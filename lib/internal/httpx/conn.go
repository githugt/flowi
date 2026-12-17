// SPDX-License-Identifier: Apache-2.0

package httpx

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/url"
	"time"
)

// Conn is what the connection that carried an attempt looked like: where the name led, where it connected, whether
// the connection was one already open, and what the TLS handshake agreed on. It holds no secret: an address, a protocol
// version and the public parts of the server's certificates.
type Conn struct {
	Host   string   // the host the request named
	Addrs  []string // every address the lookup gave, in the order given; empty for an address that is an IP, or a reused connection
	Remote string   // the address connected to, as ip:port
	Local  string   // this side's address, as ip:port
	Reused bool     // the connection was open already, so there was no lookup, connect or handshake
	Idle   time.Duration
	Proxy  string // the proxy the request went through, without credentials; "" for none
	TLS    *TLSInfo
	// Wrote is when the whole request had been written, from the start of the attempt.
	Wrote time.Duration
}

// TLSInfo is what the handshake agreed on.
type TLSInfo struct {
	Version    string // TLS 1.3
	Cipher     string // TLS_AES_128_GCM_SHA256
	ALPN       string // h2, http/1.1; "" when none was negotiated
	ServerName string
	Resumed    bool
	// Verified is true when the certificate chain led to a trusted root for the name asked for: a handshake that fails
	// verification is an error and has no response, so a response over TLS has this set.
	Verified bool
	Chain    []Cert // the server's certificates, the leaf first
}

// Cert is one certificate of the chain.
type Cert struct {
	Subject   string
	Issuer    string
	NotBefore time.Time
	NotAfter  time.Time
	Names     []string // the DNS names and addresses it is valid for
	Key       string   // "EC P-256", "RSA 2048", "Ed25519"
	Signature string   // the algorithm it was signed with
}

// TLSInfoOf describes a finished handshake; nil when the connection has none.
func TLSInfoOf(s *tls.ConnectionState) *TLSInfo {
	if s == nil || s.Version == 0 {
		return nil
	}
	info := &TLSInfo{
		Version: tls.VersionName(s.Version), Cipher: tls.CipherSuiteName(s.CipherSuite), ALPN: s.NegotiatedProtocol,
		ServerName: s.ServerName, Resumed: s.DidResume, Verified: len(s.VerifiedChains) > 0,
	}
	for _, c := range s.PeerCertificates {
		info.Chain = append(info.Chain, certOf(c))
	}
	return info
}

func certOf(c *x509.Certificate) Cert {
	names := append([]string{}, c.DNSNames...)
	for _, ip := range c.IPAddresses {
		names = append(names, ip.String())
	}
	return Cert{
		Subject: c.Subject.String(), Issuer: c.Issuer.String(), NotBefore: c.NotBefore, NotAfter: c.NotAfter,
		Names: names, Key: keyName(c.PublicKey), Signature: c.SignatureAlgorithm.String(),
	}
}

func keyName(k any) string {
	switch k := k.(type) {
	case *ecdsa.PublicKey:
		return "EC " + k.Curve.Params().Name
	case *rsa.PublicKey:
		return fmt.Sprintf("RSA %d", k.N.BitLen())
	case ed25519.PublicKey:
		return "Ed25519"
	}
	return ""
}

// proxyShown is the proxy a request to target goes through, as scheme://host:port with no credentials; "" for none.
func proxyShown(choose func(*url.URL) (*url.URL, error), target *url.URL) string {
	u, err := choose(target)
	if err != nil || u == nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}
