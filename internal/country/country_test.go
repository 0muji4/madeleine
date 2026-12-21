package country

import (
	"encoding/binary"
	"maps"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// writeDatabase writes to path an MMDB file of IPv4 networks with 24-bit records, which maps each network in records to its record.
func writeDatabase(t *testing.T, path string, records map[netip.Prefix]map[string]any) {
	t.Helper()
	// Each node holds its two children: the index of a node, or the negative of 1 + the index of a record in data.
	type node [2]int
	nodes := []node{{}}
	var data [][]byte
	for prefix, record := range records {
		bits := binary.BigEndian.Uint32(prefix.Addr().AsSlice())
		n := 0
		for i := range prefix.Bits() {
			bit := bits >> (31 - i) & 1
			if i == prefix.Bits()-1 {
				data = append(data, encode(record))
				nodes[n][bit] = -len(data)
				break
			}
			if nodes[n][bit] <= 0 {
				nodes = append(nodes, node{})
				nodes[n][bit] = len(nodes) - 1
			}
			n = nodes[n][bit]
		}
	}
	// A record of the node count means no data. A record above it points into the data section, which starts after a 16-byte separator.
	count := len(nodes)
	var file, section []byte
	starts := make([]int, len(data))
	for i, d := range data {
		starts[i] = len(section)
		section = append(section, d...)
	}
	for _, n := range nodes {
		for _, child := range n {
			value := count
			if child > 0 {
				value = child
			} else if child < 0 {
				value = count + 16 + starts[-child-1]
			}
			file = append(file, byte(value>>16), byte(value>>8), byte(value))
		}
	}
	file = append(file, make([]byte, 16)...)
	file = append(file, section...)
	file = append(file, "\xab\xcd\xefMaxMind.com"...)
	file = append(file, encode(map[string]any{
		"binary_format_major_version": uint16(2),
		"ip_version":                  uint16(4),
		"record_size":                 uint16(24),
		"node_count":                  uint16(count),
	})...)
	if err := os.WriteFile(path, file, 0o644); err != nil {
		t.Fatal(err)
	}
}

// encode returns v in the data format of MMDB. It supports strings and maps of fewer than 29 bytes or entries, and uint16.
func encode(v any) []byte {
	switch v := v.(type) {
	case string:
		return append([]byte{2<<5 | byte(len(v))}, v...)
	case uint16:
		return []byte{5<<5 | 2, byte(v >> 8), byte(v)}
	case map[string]any:
		out := []byte{7<<5 | byte(len(v))}
		for _, key := range slices.Sorted(maps.Keys(v)) {
			out = append(out, encode(key)...)
			out = append(out, encode(v[key])...)
		}
		return out
	}
	panic("encode does not support the type of the value")
}

func TestDatabaseFindsTheCountryInEachFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "country.mmdb")
	writeDatabase(t, path, map[netip.Prefix]map[string]any{
		// MaxMind GeoLite2 and DB-IP Lite.
		netip.MustParsePrefix("1.0.0.0/8"): {"country": map[string]any{"iso_code": "jp", "names": map[string]any{"en": "Japan"}}},
		// IPinfo Lite.
		netip.MustParsePrefix("2.0.0.0/8"): {"country_code": "US", "country": "United States"},
		netip.MustParsePrefix("3.0.0.0/8"): {"continent": "AS"},
	})
	tests := []struct {
		addr string
		want string
	}{
		{addr: "1.2.3.4", want: "JP"},
		{addr: "::ffff:1.2.3.4", want: "JP"},
		{addr: "2.2.3.4", want: "US"},
		{addr: "3.2.3.4", want: ""},
		{addr: "4.2.3.4", want: ""},
		{addr: "2001:db8::1", want: ""},
	}
	database := Open(path)

	for _, tt := range tests {
		got := database.Country(netip.MustParseAddr(tt.addr))

		if got != tt.want {
			t.Errorf("Country(%s) = %q, want %q", tt.addr, got, tt.want)
		}
	}
}

func TestDatabaseReloadsAChangedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "country.mmdb")
	addr := netip.MustParseAddr("1.2.3.4")
	writeDatabase(t, path, map[netip.Prefix]map[string]any{netip.MustParsePrefix("1.0.0.0/8"): {"country_code": "JP"}})
	database := Open(path)
	writeDatabase(t, path, map[netip.Prefix]map[string]any{netip.MustParsePrefix("1.0.0.0/8"): {"country_code": "US"}})
	if err := os.Chtimes(path, time.Time{}, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := database.Country(addr); got != "JP" {
		t.Errorf("Country(%s) before Reload = %q, want %q", addr, got, "JP")
	}

	database.Reload()

	if got := database.Country(addr); got != "US" {
		t.Errorf("Country(%s) after Reload = %q, want %q", addr, got, "US")
	}
}

func TestDatabaseFindsNoCountryWithoutALoadedFile(t *testing.T) {
	invalid := filepath.Join(t.TempDir(), "invalid.mmdb")
	if err := os.WriteFile(invalid, []byte("not an MMDB file"), 0o644); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		path string
	}{
		{name: "no_path", path: ""},
		{name: "missing_file", path: filepath.Join(t.TempDir(), "missing.mmdb")},
		{name: "invalid_file", path: invalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			database := Open(tt.path)

			if database.Loaded() {
				t.Errorf("Open(%q).Loaded() = true, want false", tt.path)
			}
			if got := database.Country(netip.MustParseAddr("1.2.3.4")); got != "" {
				t.Errorf("Open(%q).Country(1.2.3.4) = %q, want none", tt.path, got)
			}
		})
	}
}
