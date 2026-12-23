// Package hwids looks up vendor and product names in the usb.ids and pci.ids
// files that distributions install.
package hwids

import (
	"bufio"
	"os"
	"strings"
	"sync"
)

type database struct {
	paths []string

	once     sync.Once
	vendors  map[string]string
	products map[string]string // keyed by "vendor:product"
}

// The databases are shared so that each file is parsed at most once.
var (
	// Installed by usbutils or hwdata.
	usbDB = &database{paths: []string{
		"/usr/share/misc/usb.ids",
		"/usr/share/hwdata/usb.ids",
		"/var/lib/usbutils/usb.ids",
	}}
	// Installed by pciutils or hwdata.
	pciDB = &database{paths: []string{
		"/usr/share/misc/pci.ids",
		"/usr/share/hwdata/pci.ids",
	}}
)

// LookupUSB returns the vendor and product names listed in usb.ids. Names that
// are not listed are returned as empty strings.
func LookupUSB(vendor, product string) (string, string) {
	return usbDB.lookup(vendor, product)
}

// LookupPCI returns the vendor and device names listed in pci.ids. Names that
// are not listed are returned as empty strings.
func LookupPCI(vendor, device string) (string, string) {
	return pciDB.lookup(vendor, device)
}

func (db *database) lookup(vendor, product string) (string, string) {
	db.once.Do(db.load)
	vendor, product = strings.ToLower(vendor), strings.ToLower(product)
	return db.vendors[vendor], db.products[vendor+":"+product]
}

func (db *database) load() {
	db.vendors = map[string]string{}
	db.products = map[string]string{}
	for _, p := range db.paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		defer f.Close()
		db.parse(bufio.NewScanner(f))
		return
	}
}

// parse reads the vendor list, in which each "vvvv  Vendor name" line is followed
// by its "\tpppp  Product name" lines. PCI subsystems, indented by two tabs, and
// the sections after the list (device classes, HID usages, and so on) are ignored.
func (db *database) parse(sc *bufio.Scanner) {
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	vendor := ""
	for sc.Scan() {
		line := sc.Text()
		if line == "" || line[0] == '#' {
			continue
		}
		if line[0] == '\t' {
			if vendor == "" || len(line) < 7 || line[1] == '\t' {
				continue
			}
			id, name, ok := strings.Cut(line[1:], "  ")
			if ok && len(id) == 4 {
				db.products[vendor+":"+strings.ToLower(id)] = strings.TrimSpace(name)
			}
			continue
		}
		id, name, ok := strings.Cut(line, "  ")
		if !ok || len(id) != 4 {
			// A line such as "C 00  ..." starts the next section.
			if len(line) > 1 && line[1] == ' ' {
				return
			}
			continue
		}
		vendor = strings.ToLower(id)
		db.vendors[vendor] = strings.TrimSpace(name)
	}
}
