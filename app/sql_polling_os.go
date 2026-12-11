package app

import (
	"context"
	"database/sql"
	"regexp"
	"strings"
	"time"

	"github.com/pkg/errors"
)

var atatVersionRegex = regexp.MustCompile(`(?m) on\s(?P<os>.*)\s<(?P<arch>.*)>`)
var systemRegex = regexp.MustCompile(`System Manufacturer: '(.*?)', System Model: '([^']*)'`)

func parseSystem(s string) (mfr, model string, ok bool) {
	m := systemRegex.FindStringSubmatch(s)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

func (wrap *SqlServerWrapper) PollManufacturer() error {
	wrap.RLock()
	major := wrap.MajorVersion
	wrap.RUnlock()

	if major < 13 { // Only support 2016 and higher
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// this line is kept on rollover so we only poll the first one
	query := "EXEC sys.sp_readerrorlog 0, 1, N'System Manufacturer';"
	var logDate time.Time
	var processInfo, text string

	err := wrap.DB.QueryRowContext(ctx, query).Scan(&logDate, &processInfo, &text)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return errors.Wrap(err, "sp_readerrorlog")
	}

	mfg, model, ok := parseSystem(text)
	if ok {
		wrap.Lock()
		wrap.SystemManufacturer = mfg
		wrap.SystemModel = model
		wrap.Unlock()
	}
	return nil
}

func (wrap *SqlServerWrapper) PollContainer() error {
	wrap.RLock()
	major := wrap.MajorVersion
	wrap.RUnlock()

	if major <= 13 { // SQL Server 2016 and earlier
		return nil
	}

	query := `
	SELECT
		 host_platform = (SELECT host_platform FROM sys.dm_os_host_info) 			-- 2017
		,host_distribution = (SELECT host_distribution FROM sys.dm_os_host_info) 	-- 2017
	`
	if major >= 15 { // SQL Server 2019 and later
		query += `
		,container_type = (SELECT container_type FROM sys.dm_os_sys_info) 			-- 2019
		,container_type_desc = (SELECT container_type_desc FROM sys.dm_os_sys_info)	-- 2019
	`
	} else {
		query += `
		,container_type = 0 		
		,container_type_desc = ''
	`
	}

	var platform, distr, cdesc string
	var ctype int32
	err := wrap.DB.QueryRow(query).Scan(&platform, &distr, &ctype, &cdesc)
	if err != nil {
		return err
	}
	wrap.Lock()
	wrap.HostPlatform = platform
	wrap.HostDistribution = distr
	wrap.ContainerType = ctype
	wrap.ContainerDescription = cdesc
	wrap.Unlock()
	return nil
}

// PollOS reads @@VERSION for the operating system information
func (wrap *SqlServerWrapper) PollOS() error {
	var rawVersion string
	err := wrap.DB.QueryRow("SELECT @@VERSION").Scan(&rawVersion)
	if err != nil {
		return errors.Wrap(err, "select @@version")
	}
	version := parseatatversion(rawVersion)
	wrap.Lock()
	wrap.OSName = version.os
	wrap.OSArch = version.arch
	wrap.Unlock()
	return nil
}

type atatversion struct {
	os   string
	arch string
}

// parseatatversion takes the result of @@VERSION and returns
// the parsed values
func parseatatversion(s string) atatversion {
	v := atatversion{os: "unknown", arch: "unknown"}
	m := atatVersionRegex.FindStringSubmatch(s)
	if m == nil {
		return v
	}
	if os := m[atatVersionRegex.SubexpIndex("os")]; os != "" {
		v.os = os
	}
	if arch := m[atatVersionRegex.SubexpIndex("arch")]; arch != "" {
		v.arch = strings.ToLower(arch)
	}
	return v
}
