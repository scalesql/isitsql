package ad

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseName(t *testing.T) {
	assert := assert.New(t)
	u, d, err := ParseName("bill@mydomain.com")
	assert.NoError(err)
	assert.Equal("bill", u)
	assert.Equal("mydomain.com", d)
}

func TestParseCN(t *testing.T) {
	assert := assert.New(t)
	type test struct {
		got  string
		want string
	}
	tests := []test{
		{"CN=eus-sql-dpa-sysadmin,OU=org-sqlgroups,OU=org,DC=core,DC=org,DC=us,DC=loc", "eus-sql-dpa-sysadmin"},
		{"CN=sql backup shares,OU=Security Groups,OU=Groups,OU=Org,DC=domain,DC=com", "sql backup shares"},
		{"CN=sql-sysadmins,CN=Users,DC=demo,DC=loc", "sql-sysadmins"},
	}
	for _, tc := range tests {

		got := parseCN(tc.got)
		println(got)
		assert.Equal(tc.want, got)
	}
}

// These all fail before any network connection is made
func TestValidateRejects(t *testing.T) {
	assert := assert.New(t)
	type test struct {
		user, password, domain, group string
		want                          string
	}
	tests := []test{
		{"bill@other.com", "pw", "example.com", "admins", "logins are only allowed for the 'example.com' domain"},
		{"x@ldap://attacker-host", "pw", "example.com", "admins", "logins are only allowed for the 'example.com' domain"},
		{"bill@example.com.evil.com", "pw", "example.com", "admins", "logins are only allowed for the 'example.com' domain"},
		{"bill", "pw", "example.com", "admins", "parsename: expected username@domain format"},
		{"bill@EXAMPLE.com", "", "example.com", "admins", "invalid credentials"},
		{"bill@example.com", "pw", "", "admins", "domain and group are required"},
		{"bill@example.com", "pw", "example.com", "", "domain and group are required"},
	}
	for _, tc := range tests {
		u, err := Validate(tc.user, tc.password, tc.domain, tc.group, true)
		assert.EqualError(err, tc.want, tc.user)
		assert.False(u.Admin, tc.user)
	}
}
