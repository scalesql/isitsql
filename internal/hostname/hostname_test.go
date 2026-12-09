package hostname

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCleanHost(t *testing.T) {
	assert := assert.New(t)
	tests := []struct {
		in   string
		want string
	}{
		{"db01", "db01"},
		{"db01.corp.com", "db01.corp.com"},
		{"db01.corp.com.", "db01.corp.com"},
		{"  db01  ", "db01"},
		{"db01\\SQL2019", "db01"},
		{"db01\\SQL2019,1433", "db01"},
		{"db01,1433", "db01"},
		{"db01:1433", "db01"},
		{"db01.corp.com:1433", "db01.corp.com"},
		{"db01.corp.com\\inst,1433", "db01.corp.com"},
		{"tcp:db01,1433", "db01"},
		{"TCP:db01.corp.com\\inst", "db01.corp.com"},
		{"10.0.0.5", "10.0.0.5"},
		{"10.0.0.5\\inst", "10.0.0.5"},
		{"10.0.0.5,1433", "10.0.0.5"},
		{"10.0.0.5:1433", "10.0.0.5"},
		{"::1", "::1"},
		{"fe80::1", "fe80::1"},
		{"fe80::1%eth0", "fe80::1%eth0"},
		{"[::1]", "::1"},
		{"[::1]:1433", "::1"},
		{"[fe80::1%eth0]:1433", "fe80::1%eth0"},
		{"[2001:db8::10],1433", "2001:db8::10"},
		{"2001:db8::10\\inst", "2001:db8::10"},
		{"", ""},
	}
	for _, tc := range tests {
		assert.Equal(tc.want, CleanHost(tc.in), "input: %q", tc.in)
	}
}
