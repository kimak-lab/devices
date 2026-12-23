package usb

import (
	"bufio"
	"os"
	"strings"
	"sync"
)

// idPaths lists where distributions install usb.ids (usbutils or hwdata).
var idPaths = []string{
	"/usr/share/misc/usb.ids",
	"/usr/share/hwdata/usb.ids",
	"/var/lib/usbutils/usb.ids",
}

type idDB struct {
	once     sync.Once
	vendors  map[string]string
	products map[string]string // keyed by "vendor:product"
}

func newIDDB() *idDB { return &idDB{} }

// defaultDB is shared so that usb.ids is parsed at most once.
var defaultDB = newIDDB()

// LookupIDs returns the vendor and product names listed in usb.ids. Names that
// are not listed are returned as empty strings.
func LookupIDs(vendor, product string) (string, string) {
	return defaultDB.lookup(vendor, product)
}

func (db *idDB) lookup(vendor, product string) (string, string) {
	db.once.Do(db.load)
	vendor, product = strings.ToLower(vendor), strings.ToLower(product)
	return db.vendors[vendor], db.products[vendor+":"+product]
}

func (db *idDB) load() {
	db.vendors = map[string]string{}
	db.products = map[string]string{}
	for _, p := range idPaths {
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
// by its "\tpppp  Product name" lines. The sections after it (device classes, HID
// usages, and so on) are ignored.
func (db *idDB) parse(sc *bufio.Scanner) {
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
