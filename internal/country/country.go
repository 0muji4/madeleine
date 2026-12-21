// Package country finds the country of an IP address in an MMDB file that the operator provides.
package country

import (
	"log"
	"net/netip"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/oschwald/maxminddb-golang/v2"
)

// Database holds in memory the MMDB file at a path, such as MaxMind GeoLite2, IPinfo Lite or DB-IP Lite.
type Database struct {
	path   string
	reader atomic.Pointer[maxminddb.Reader]
	// modTime is the modification time of the loaded file. Only Reload reads and writes it.
	modTime time.Time
}

// Open loads the MMDB file at path. If path is empty or the file cannot be loaded, the database finds no country until Reload loads it.
func Open(path string) *Database {
	d := &Database{path: path}
	d.Reload()
	return d
}

// Reload loads the file again if its modification time changed since the last load, so that the operator can update it by replacing it.
// Call it from one goroutine at a time.
func (d *Database) Reload() {
	if d.path == "" {
		return
	}
	info, err := os.Stat(d.path)
	if err != nil {
		log.Printf("country: reading the database file: %v", err)
		return
	}
	if info.ModTime().Equal(d.modTime) {
		return
	}
	// Read the file into memory instead of mapping it, so that overwriting the file does not change the database in use.
	content, err := os.ReadFile(d.path)
	if err != nil {
		log.Printf("country: reading the database file: %v", err)
		return
	}
	reader, err := maxminddb.OpenBytes(content)
	if err != nil {
		log.Printf("country: loading the database file: %v", err)
		return
	}
	d.reader.Store(reader)
	d.modTime = info.ModTime()
}

// Loaded reports whether the database holds a loaded file.
func (d *Database) Loaded() bool {
	return d.reader.Load() != nil
}

// Country returns the uppercase two-letter country code of ISO 3166-1 of addr, or an empty string if it is not found.
func (d *Database) Country(addr netip.Addr) string {
	reader := d.reader.Load()
	if reader == nil {
		return ""
	}
	result := reader.Lookup(addr.Unmap())
	// IPinfo Lite holds the code in country_code, and the name in country. MaxMind GeoLite2 and DB-IP Lite hold the code in country.iso_code.
	var code string
	if err := result.DecodePath(&code, "country_code"); err != nil || code == "" {
		code = ""
		if err := result.DecodePath(&code, "country", "iso_code"); err != nil {
			return ""
		}
	}
	return strings.ToUpper(code)
}
