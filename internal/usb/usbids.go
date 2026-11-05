package usb

import (
	"bufio"
	"os"
	"strings"
	"sync"
)

// Lokasi umum database usb.ids (paket usbutils / hwdata).
var idPaths = []string{
	"/usr/share/misc/usb.ids",
	"/usr/share/hwdata/usb.ids",
	"/var/lib/usbutils/usb.ids",
}

type idDB struct {
	once     sync.Once
	vendors  map[string]string
	products map[string]string // kunci "vvvv:pppp"
}

func newIDDB() *idDB { return &idDB{} }

// defaultDB dipakai bersama oleh semua pemakai paket (USB dan Bluetooth Modalias).
var defaultDB = newIDDB()

// LookupIDs mengembalikan nama vendor dan produk dari database usb.ids.
// String kosong jika tidak dikenal.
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

// Format: "vvvv  Nama vendor", lalu "\tpppp  Nama produk" di bawahnya.
// Bagian setelah daftar vendor (class, HID, dll.) diawali huruf + spasi; berhenti di sana.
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
			// Mulai bagian "C 00  ..." (class) atau lainnya: daftar vendor selesai.
			if len(line) > 1 && line[1] == ' ' {
				return
			}
			continue
		}
		vendor = strings.ToLower(id)
		db.vendors[vendor] = strings.TrimSpace(name)
	}
}
