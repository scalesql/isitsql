package ad

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testCA struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

func newTestCA(t *testing.T, name string) testCA {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: name},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	return testCA{cert: cert, key: key}
}

// issue returns a server certificate for the names signed by the CA
func (ca testCA) issue(t *testing.T, notAfter time.Time, names ...string) *x509.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: "dc"},
		DNSNames:     names,
		NotBefore:    time.Now().Add(-2 * time.Hour),
		NotAfter:     notAfter,
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, &key.PublicKey, ca.key)
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	return cert
}

func TestVerifyServerCertificate(t *testing.T) {
	assert := assert.New(t)
	trusted := newTestCA(t, "Trusted Test CA")
	other := newTestCA(t, "Unknown Test CA")
	roots := x509.NewCertPool()
	roots.AddCert(trusted.cert)
	good := time.Now().Add(time.Hour)
	expired := time.Now().Add(-time.Hour)

	type test struct {
		name string
		cert *x509.Certificate
		want string // prefix of the error or empty for no error
	}
	tests := []test{
		{"domain name", trusted.issue(t, good, "example.com"), ""},
		{"dc in domain", trusted.issue(t, good, "dc01.example.com"), ""},
		{"dc in child domain", trusted.issue(t, good, "DC01.corp.Example.com"), ""},
		{"wrong domain", trusted.issue(t, good, "dc01.other.com"), "name: certificate is for [dc01.other.com]"},
		{"look-alike domain", trusted.issue(t, good, "dc01.notexample.com"), "name:"},
		{"domain as prefix", trusted.issue(t, good, "example.com.evil.com"), "name:"},
		{"no names", trusted.issue(t, good), "name:"},
		{"untrusted issuer", other.issue(t, good, "example.com"), "chain: issuer 'CN=Unknown Test CA' is not trusted"},
		{"expired", trusted.issue(t, expired, "example.com"), "chain:"},
	}
	for _, tc := range tests {
		err := verifyServerCertificate([]*x509.Certificate{tc.cert}, "example.com", roots)
		if tc.want == "" {
			assert.NoError(err, tc.name)
			continue
		}
		if assert.Error(err, tc.name) {
			assert.Contains(err.Error(), tc.want, tc.name)
		}
	}

	assert.Error(verifyServerCertificate(nil, "example.com", roots), "no certificate")
}

// A bad certificate only fails the login if it is required
func TestCheckServerCertificateRequire(t *testing.T) {
	assert := assert.New(t)
	trusted := newTestCA(t, "Trusted Test CA")
	other := newTestCA(t, "Unknown Test CA")
	roots := x509.NewCertPool()
	roots.AddCert(trusted.cert)
	bad := []*x509.Certificate{other.issue(t, time.Now().Add(time.Hour), "example.com")}
	good := []*x509.Certificate{trusted.issue(t, time.Now().Add(time.Hour), "dc01.example.com")}

	assert.Error(checkServerCertificate(bad, "example.com", roots, true))
	assert.NoError(checkServerCertificate(bad, "example.com", roots, false))
	assert.NoError(checkServerCertificate(good, "example.com", roots, true))
}

// Runs the check through a real TLS handshake
func TestLdapTLSConfigHandshake(t *testing.T) {
	assert := assert.New(t)
	trusted := newTestCA(t, "Trusted Test CA")
	other := newTestCA(t, "Unknown Test CA")
	roots := x509.NewCertPool()
	roots.AddCert(trusted.cert)

	handshake := func(ca testCA, name string, requireCert bool) error {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		require.NoError(t, err)
		tmpl := &x509.Certificate{
			SerialNumber: big.NewInt(3),
			Subject:      pkix.Name{CommonName: "dc"},
			DNSNames:     []string{name},
			NotBefore:    time.Now().Add(-time.Hour),
			NotAfter:     time.Now().Add(time.Hour),
			KeyUsage:     x509.KeyUsageDigitalSignature,
			ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		}
		der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, &key.PublicKey, ca.key)
		require.NoError(t, err)
		ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
			Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
		})
		require.NoError(t, err)
		defer ln.Close()
		go func() {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.(*tls.Conn).Handshake()
			c.Close()
		}()
		conn, err := tls.Dial("tcp", ln.Addr().String(), ldapTLSConfig("example.com", roots, requireCert))
		if err == nil {
			conn.Close()
		}
		return err
	}

	assert.NoError(handshake(trusted, "dc01.example.com", true), "trusted dc")
	assert.Error(handshake(other, "dc01.example.com", true), "untrusted issuer")
	assert.Error(handshake(trusted, "dc01.other.com", true), "wrong domain")
	assert.NoError(handshake(other, "dc01.other.com", false), "not required")
}
