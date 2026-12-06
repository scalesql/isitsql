package app

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/pkg/errors"
)

// IsItSQLTOML is the structure of isitsql.toml in the executable folder
type IsItSQLTOML struct {
	Repository struct {
		Host       string `toml:"host"`
		Database   string `toml:"database"`
		Credential string `toml:"credential"`
	} `toml:"repository"`
	Polling struct {
		ConnectionLifetimeMinutes int `toml:"connection_lifetime"`
	} `toml:"polling"`
	Auth struct {
		LoginDomain string `toml:"login_domain"`
		AdminGroup  string `toml:"admin_group"`
		// RequireDomainCertificate fails the login unless the domain controller's
		// certificate is trusted by this machine and issued to the domain
		RequireDomainCertificate bool `toml:"require_domain_certificate"`
	} `toml:"auth"`
}

// readTOML reads isitsql.toml from the executable folder.
// If the file doesn't exist, it returns an empty configuration and false.
func readTOML() (IsItSQLTOML, bool, error) {
	var config IsItSQLTOML
	exe, err := os.Executable()
	if err != nil {
		return config, false, errors.Wrap(err, "os.executable")
	}
	fileName := filepath.Join(filepath.Dir(exe), "isitsql.toml")
	if _, err := os.Stat(fileName); os.IsNotExist(err) {
		return config, false, nil
	}
	/* #nosec G304 */
	fileBody, err := os.ReadFile(fileName)
	if err != nil {
		return config, true, errors.Wrap(err, "os.readfile")
	}
	err = toml.Unmarshal(fileBody, &config)
	if err != nil {
		return config, true, errors.Wrap(err, "toml.unmarshal")
	}
	return config, true, nil
}

// loginAuth returns the domain and admin group for domain logins.
// These only come from isitsql.toml so they can't be changed from a browser.
// The file is read on each login so a change doesn't need a restart.
func loginAuth() (domain string, group string, requireCert bool, err error) {
	config, _, err := readTOML()
	if err != nil {
		return "", "", false, errors.Wrap(err, "isitsql.toml")
	}
	domain = strings.TrimSpace(config.Auth.LoginDomain)
	group = strings.TrimSpace(config.Auth.AdminGroup)
	if domain == "" || group == "" {
		return "", "", false, errors.New("domain login is not configured: set login_domain and admin_group in the [auth] section of isitsql.toml")
	}
	if strings.ContainsAny(domain, "/:@ ") {
		return "", "", false, errors.New("isitsql.toml: auth.login_domain must be a plain domain name like example.com")
	}
	return domain, group, config.Auth.RequireDomainCertificate, nil
}
