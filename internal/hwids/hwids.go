// Package hwids looks up vendor and product names in the usb.ids and pci.ids
// files that distributions install.
package hwids

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"strings"
	"sync"
)

// id is a vendor and product ID in lower case.
type id struct{ vendor, product string }

type names struct{ vendor, product string }

// database finds names in a file. It only keeps the names that were asked for:
// the files list tens of thousands, and a computer has a few of those devices.
type database struct {
	paths []string

	mu    sync.Mutex
	found map[id]names // Also holds the IDs that are not listed.
}

// The databases are shared so that each name is read at most once.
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
	key := id{strings.ToLower(vendor), strings.ToLower(product)}
	db.mu.Lock()
	defer db.mu.Unlock()
	n, ok := db.found[key]
	if !ok {
		n = db.read(key)
		if db.found == nil {
			db.found = map[id]names{}
		}
		db.found[key] = n
	}
	return n.vendor, n.product
}

func (db *database) read(key id) names {
	for _, p := range db.paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		defer f.Close()
		return find(f, key)
	}
	return names{}
}

// find reads the vendor list, in which each "vvvv  Vendor name" line is followed
// by its "\tpppp  Product name" lines. PCI subsystems, indented by two tabs, and
// the sections after the list (device classes, HID usages, and so on) are ignored.
// Lines are compared in the read buffer, so only the names found are copied.
func find(r io.Reader, key id) names {
	var n names
	inVendor := false
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		if line[0] == '\t' {
			if inVendor {
				if name, ok := entry(line[1:], key.product); ok {
					n.product = name
					return n
				}
			}
			continue
		}
		// The products of the vendor end at the next vendor, and the list ends at a
		// line such as "C 00  ...", which starts the next section.
		if inVendor || len(line) > 1 && line[1] == ' ' {
			return n
		}
		n.vendor, inVendor = entry(line, key.vendor)
	}
	return n
}

// entry returns the name in an "iiii  Name" line, if the line is about the given
// ID.
func entry(line []byte, id string) (string, bool) {
	listed, name, ok := bytes.Cut(line, []byte("  "))
	if !ok || len(listed) != 4 || !strings.EqualFold(string(listed), id) {
		return "", false
	}
	return string(bytes.TrimSpace(name)), true
}
