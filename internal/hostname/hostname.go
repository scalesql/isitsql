// Package hostname parses host names from SQL Server style addresses.
package hostname

import "strings"

// CleanHost returns the pingable host from a SQL Server style address:
// host, host.domain.com, IPv4, IPv6, with optional tcp: prefix, \instance and :port or ,port.
// A bare IPv6 address with a port must be bracketed, such as [::1]:1433.
func CleanHost(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 4 && strings.EqualFold(s[:4], "tcp:") {
		s = s[4:]
	}
	if i := strings.IndexByte(s, ','); i >= 0 { // ,port
		s = s[:i]
	}
	if i := strings.IndexByte(s, '\\'); i >= 0 { // \instance (and anything after it)
		s = s[:i]
	}
	if strings.HasPrefix(s, "[") { // [ipv6] or [ipv6]:port
		if i := strings.IndexByte(s, ']'); i > 0 {
			return s[1:i]
		}
	}
	if strings.Count(s, ":") == 1 { // host:port or ipv4:port; bare IPv6 has 2+ colons
		s = s[:strings.IndexByte(s, ':')]
	}
	return strings.TrimSuffix(s, ".")
}
