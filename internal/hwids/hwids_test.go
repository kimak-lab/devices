package hwids

import (
	"os"
	"path/filepath"
	"testing"
)

const pciIDs = `# List of PCI ID's
1002  Advanced Micro Devices, Inc. [AMD/ATI]
	15d8  Picasso/Raven 2 [Radeon Vega Series / Radeon Vega Mobile Series]
		103c 8615  Pavilion Laptop 15-cw1xxx
	73BF  Navi 21
8086  Intel Corporation
	9a49  TigerLake-LP GT2 [Iris Xe Graphics]

C 03  Display controller
	00  VGA compatible controller
`

func TestLookup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pci.ids")
	if err := os.WriteFile(path, []byte(pciIDs), 0o644); err != nil {
		t.Fatal(err)
	}
	db := &database{paths: []string{path + ".missing", path}}

	const amd = "Advanced Micro Devices, Inc. [AMD/ATI]"
	for _, tt := range []struct{ vendor, product, wantVendor, wantProduct string }{
		{"1002", "15d8", amd, "Picasso/Raven 2 [Radeon Vega Series / Radeon Vega Mobile Series]"},
		{"1002", "73BF", amd, "Navi 21"},
		{"8086", "9A49", "Intel Corporation", "TigerLake-LP GT2 [Iris Xe Graphics]"},
		{"8086", "15d8", "Intel Corporation", ""},
		{"103c", "8615", "", ""},
	} {
		vendor, product := db.lookup(tt.vendor, tt.product)
		if vendor != tt.wantVendor || product != tt.wantProduct {
			t.Errorf("lookup(%s, %s) = %q, %q, want %q, %q", tt.vendor, tt.product, vendor, product, tt.wantVendor, tt.wantProduct)
		}
	}

	missing := &database{paths: []string{path + ".missing"}}
	if vendor, product := missing.lookup("1002", "15d8"); vendor != "" || product != "" {
		t.Errorf("lookup without a file = %q, %q, want empty names", vendor, product)
	}
}
