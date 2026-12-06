package ad

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/go-ldap/ldap/v3"
	"github.com/pkg/errors"
	"github.com/sirupsen/logrus"
)

type User struct {
	Account string
	Name    string
	Admin   bool
}

// ParseName returns user and domain from user@domain
func ParseName(userName string) (string, string, error) {
	parts := strings.Split(userName, "@")
	if len(parts) != 2 {
		return "", "", errors.New("expected username@domain format")
	}
	return parts[0], parts[1], nil
}

// Login is commented out because it takes the LDAP server from the user name.
// Use Validate, which only connects to the configured domain.
//
// Login atttempts to login
// func Login(user, password string, verbose bool) error {
// 	_, domain, err := ParseName(user)
// 	if err != nil {
// 		return errors.Wrap(err, "parsename")
// 	}
//
// 	conn, err := getLdapConnection(domain, 389, true)
// 	if err != nil {
// 		return errors.Wrap(err, "getldapconnection")
// 	}
// 	defer conn.Close()
//
// 	//err = l.Bind("gauss@mathematicians.example.com", "password")
// 	//err = l.Bind("cn=gauss,dc=example,dc=com", "password")
// 	err = conn.Bind(user, password)
// 	if err != nil {
// 		if strings.HasPrefix(err.Error(), "LDAP Result Code 49") {
// 			return errors.New("invalid credentials")
// 		}
// 		// fmt.Printf("%#v\n", []byte(err.Error()))
// 		// b = bytes.Trim(b, "\x00")
// 		return errors.Wrap(err, "conn.bind")
// 	}
//
// 	return nil
// }

// // Determines whether a user is a member of a group
// func UserHasGroup(user, password, group string) (bool, error) {
// 	groups, err := Groups(user, password)
// 	if err != nil {
// 		return false, errors.Wrap(err, "groups")
// 	}
// 	for _, g := range groups {
// 		if strings.EqualFold(group, g) {
// 			return true, nil
// 		}
// 	}
// 	return false, nil
// }

// Validate binds as the user and sets Admin if the user is in the group.
// The user must be user@domain and that domain must match the configured
// domain.  The LDAP server is always the configured domain and never
// comes from the user name.
func Validate(user, password, domain, group string, requireCert bool) (User, error) {
	user = strings.TrimSpace(user)
	u := User{Account: user}
	if domain == "" || group == "" {
		return u, errors.New("domain and group are required")
	}
	_, userDomain, err := ParseName(user)
	if err != nil {
		return u, errors.Wrap(err, "parsename")
	}
	if !strings.EqualFold(userDomain, domain) {
		return u, fmt.Errorf("logins are only allowed for the '%s' domain", domain)
	}
	if password == "" {
		// an empty password is an anonymous bind and that always succeeds
		return u, errors.New("invalid credentials")
	}

	conn, err := getLdapConnection(domain, 389, requireCert)
	if err != nil {
		return u, errors.Wrap(err, "getldapconnection")
	}
	defer conn.Close()

	err = conn.Bind(user, password)
	if err != nil {
		logrus.Errorf("login: bind: %s: %v", user, err)
		if strings.HasPrefix(err.Error(), "LDAP Result Code 49") {
			return u, errors.New("invalid credentials")
		}
		return u, errors.Wrap(err, "bind")
	}
	logrus.Infof("login: bind: %s: password accepted", user)

	// searchRequest := ldap.NewSearchRequest(
	// 	"dc=infrastructure,dc=us,dc=loc",
	// 	ldap.ScopeWholeSubtree,
	// 	ldap.NeverDerefAliases,
	// 	0,
	// 	0,
	// 	false,
	// 	//"(samAccountName=test)", // This works
	// 	"(userPrincipalName=bgraziano@domain.us.loc)", // This works
	// 	//[]string{"cn", "name", "memberOf", "displayName"}, // can it be something else than "cn"?
	// 	// []string{"*"}, // this gets all
	// 	[]string{"memberOf"},
	// 	nil,
	// )
	dc := domainToDC(domain)
	userPrincipal := fmt.Sprintf("(userPrincipalName=%s)", ldap.EscapeFilter(user))

	//fmt.Println("dc: ", dc)
	//mt.Println("userPrincipal: ", userPrincipal)

	sr := ldap.NewSearchRequest(
		dc,
		ldap.ScopeWholeSubtree,
		ldap.NeverDerefAliases,
		0,
		0,
		false,
		//"(samAccountName=test)", // This works
		//"(userPrincipalName=test@adtest.local)", // This works
		userPrincipal,
		//[]string{"cn", "name", "memberOf", "displayName"}, // can it be something else than "cn"?
		// []string{"*"}, // this gets all
		[]string{"memberOf"},
		nil,
	)

	results, err := conn.Search(sr)
	if err != nil {
		logrus.Errorf("login: search: %s under %s: %v", userPrincipal, dc, err)
		return u, errors.Wrap(err, "search")
	}

	if len(results.Entries) > 1 {
		bad := make([]string, 0)
		for _, e := range results.Entries {
			bad = append(bad, fmt.Sprintf("%v", e))
		}
		return u, fmt.Errorf("multiple ldap entries: %s", strings.Join(bad, ", "))
	}

	if len(results.Entries) == 0 {
		logrus.Errorf("login: search: %s not found under %s", userPrincipal, dc)
		return u, errors.New("user not found in directory")
	}
	entry := results.Entries[0]
	name := parseCN(entry.DN)
	if name == "" {
		logrus.Errorf("login: search: can't get a name from '%s'", entry.DN)
		return u, fmt.Errorf("parsecn: can't get a name from '%s'", entry.DN)
	}
	u.Name = name

	groups := results.Entries[0].GetAttributeValues("memberOf")
	for _, g := range groups {
		groupName := parseCN(g)
		if strings.EqualFold(group, groupName) {
			u.Admin = true
		}
	}
	logrus.Infof("login: group: %s (%s) is in %d groups; member of '%s': %t", user, entry.DN, len(groups), group, u.Admin)

	return u, nil
}

func getLdapConnection(domain string, port int, requireCert bool) (*ldap.Conn, error) {
	var conn *ldap.Conn
	addr := net.JoinHostPort(domain, strconv.Itoa(port))
	logrus.Infof("login: ldap: connecting to %s", addr)
	// keep this well under the web server's 10 second WriteTimeout
	// or the error never reaches the browser
	conn, err := ldap.DialURL("ldap://"+addr,
		ldap.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}))
	if err != nil {
		logrus.Errorf("login: ldap: connect failed: %v", err)
		return nil, errors.Wrap(err, "ldap.dial")
	}
	logrus.Info("login: ldap: connected, starting TLS")

	// Reconnect with TLS
	// Go's built-in check is off because the certificate is usually issued
	// to the domain controller and we connect to the domain name.
	// VerifyConnection does the checking instead.
	err = conn.StartTLS(ldapTLSConfig(domain, nil, requireCert))
	if err != nil {
		logrus.Errorf("login: ldap: TLS failed: %v", err)
		conn.Close()
		return nil, errors.Wrap(err, "conn.starttls")
	}

	return conn, nil
}

// ldapTLSConfig returns the TLS settings for the domain controller.
// A nil roots uses the machine's trusted roots.
func ldapTLSConfig(domain string, roots *x509.CertPool, requireCert bool) *tls.Config {
	/* #nosec G402 verified in VerifyConnection */
	return &tls.Config{
		InsecureSkipVerify:       true,
		MinVersion:               tls.VersionTLS12,
		PreferServerCipherSuites: true,
		VerifyConnection: func(cs tls.ConnectionState) error {
			return checkServerCertificate(cs.PeerCertificates, domain, roots, requireCert)
		},
	}
}

// checkServerCertificate checks and logs the domain controller's certificate.
// The login only fails if require is true.  Otherwise a problem is logged
// as a warning so we know what would happen if it were required.
func checkServerCertificate(certs []*x509.Certificate, domain string, roots *x509.CertPool, require bool) error {
	err := verifyServerCertificate(certs, domain, roots)
	if err == nil {
		logrus.Info("login: certificate: trusted and matches the domain")
		return nil
	}
	if require {
		logrus.Errorf("login: certificate: %v", err)
		return err
	}
	logrus.Warnf("login: certificate: %v (ignored: require_domain_certificate is false)", err)
	return nil
}

// verifyServerCertificate makes two checks:
//  1. chain: the certificate chains to a CA this machine trusts.
//     A nil roots uses the machine's trusted roots.
//  2. name: the certificate is issued to the domain or a host in the domain.
//
// The error starts with "chain:" or "name:" to say which one failed.
func verifyServerCertificate(certs []*x509.Certificate, domain string, roots *x509.CertPool) error {
	if len(certs) == 0 {
		return errors.New("chain: server sent no certificate")
	}
	leaf := certs[0]
	logrus.Infof("login: certificate: subject='%s' issuer='%s' names=[%s] expires=%s",
		leaf.Subject.String(), leaf.Issuer.String(), strings.Join(leaf.DNSNames, ", "), leaf.NotAfter.Format("2006-01-02"))

	intermediates := x509.NewCertPool()
	for _, c := range certs[1:] {
		intermediates.AddCert(c)
	}
	_, err := leaf.Verify(x509.VerifyOptions{
		Roots:         roots,
		Intermediates: intermediates,
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	})
	if err != nil {
		var unknown x509.UnknownAuthorityError
		if errors.As(err, &unknown) {
			return fmt.Errorf("chain: issuer '%s' is not trusted by this machine: %v", leaf.Issuer.String(), err)
		}
		return fmt.Errorf("chain: %v", err)
	}

	if !certMatchesDomain(leaf, domain) {
		return fmt.Errorf("name: certificate is for [%s] but expected '%s' or a host in that domain",
			strings.Join(leaf.DNSNames, ", "), domain)
	}
	return nil
}

// certMatchesDomain is true if the certificate is issued to the domain
// or to a host in the domain (dc01.example.com for example.com)
func certMatchesDomain(cert *x509.Certificate, domain string) bool {
	if cert.VerifyHostname(domain) == nil {
		return true
	}
	suffix := "." + strings.ToLower(domain)
	for _, name := range cert.DNSNames {
		if strings.HasSuffix(strings.ToLower(name), suffix) {
			return true
		}
	}
	return false
}

func domainToDC(domain string) string {
	parts := strings.Split(domain, ".")

	var dcparts []string

	for _, k := range parts {
		dc := fmt.Sprintf("dc=%s", k)
		dcparts = append(dcparts, dc)
	}
	return strings.Join(dcparts, ",")
}

func parseCN(s string) string {
	if s == "" {
		return ""
	}
	//CN=eus-sql-dpa-sysadmin,OU=org-sqlgroups,OU=org,DC=core,DC=org,DC=us,DC=loc
	csvParts := strings.Split(s, ",")
	if len(csvParts) == 0 {
		return ""
	}

	first := csvParts[0]
	cn := strings.Split(first, "=")
	if len(cn) != 2 {
		return ""
	}
	if cn[0] != "CN" {
		return ""
	}
	return cn[1]
}
