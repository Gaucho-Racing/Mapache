// Package chtls makes ClickHouse clients verify the server against a pinned CA
// instead of trusting any certificate.
package chtls

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
)

// Verify returns cfg, the TLS config parsed from a ClickHouse DSN, set to
// trust only caPEM. An empty caPEM leaves cfg untouched; a CA always turns
// verification on, even if the DSN asked for skip_verify.
func Verify(cfg *tls.Config, caPEM string) (*tls.Config, error) {
	if caPEM == "" {
		return cfg, nil
	}
	if cfg == nil {
		return nil, errors.New("CLICKHOUSE_CA is set but CLICKHOUSE_URL does not use TLS (add secure=true)")
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM([]byte(caPEM)) {
		return nil, errors.New("CLICKHOUSE_CA holds no PEM certificate")
	}
	verified := cfg.Clone()
	verified.RootCAs = pool
	verified.InsecureSkipVerify = false
	return verified, nil
}
