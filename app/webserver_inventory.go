package app

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/pkg/errors"
)

func inventoryPage(w http.ResponseWriter, req *http.Request) {
	ss := servers.CloneUnique()

	context := Context{
		Title:       "Inventory - IsItSQL",
		HeaderRight: fmt.Sprintf("Refreshed: %s (%s)", time.Now().Format("15:04:05"), version),
		SortedKeys:  servers.GetSortedKeys(),
		TagList:     globalTagList.getTags(),
		SelectedTag: "",
		ErrorList:   getServerErrorList(),
		AppConfig:   getGlobalConfig(),
		Servers:     ss,
	}

	renderFS(w, "inventory", context)
}

func inventoryPageCSV(w http.ResponseWriter, req *http.Request) {
	ss := servers.CloneUnique()
	rows := make([][]string, 0)
	w.Header().Set("Content-Disposition", "attachment; filename=sql_server_inventory.csv")
	w.Header().Set("Content-Type", req.Header.Get("Content-Type"))
	row := []string{"instance", "domain", "computer", "version", "level", "update", "build", "edition", "os", "arch", "manufacturer", "model", "container", "installed", "cores", "memory_gb", "data_gb", "log_gb"}
	rows = append(rows, row)
	for _, s := range ss {
		// tags := globalTagList.ForServer(s.MapKey)
		// tagStr := strings.Join(tags, ", ")
		row = []string{s.ServerName, s.Domain, s.PhysicalName, s.VersionString, s.ProductLevel,
			s.ProductUpdateLevel, s.ProductVersion, s.ProductEdition,
			s.OSName, s.OSArch,
			s.SystemManufacturer, s.SystemModel,
			s.ContainerDescription,
			s.Installed.Format("2006-01-02"),
			strconv.Itoa(s.CpuCount),
			strconv.Itoa(int(s.PhysicalMemoryKB / (1024 * 1024))),
			strconv.Itoa(int(s.DataSizeKB / (1024 * 1024))),
			strconv.Itoa(int(s.LogSizeKB / (1024 * 1024))),
			// tagStr,
		}
		rows = append(rows, row)
	}
	writer := csv.NewWriter(w)
	writer.UseCRLF = true
	err := writer.WriteAll(rows)
	if err != nil {
		http.Error(w, errors.Wrap(err, "writer.writeall").Error(), http.StatusInternalServerError)
	}
	err = writer.Error()
	if err != nil {
		http.Error(w, errors.Wrap(err, "writer.error").Error(), http.StatusInternalServerError)
	}
}
