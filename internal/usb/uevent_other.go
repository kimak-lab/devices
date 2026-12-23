//go:build !linux

package usb

import "errors"

// watchUevents hanya tersedia di Linux; OS lain memakai jalur polling.
func watchUevents(<-chan struct{}) (<-chan string, error) {
	return nil, errors.New("netlink uevent hanya didukung di Linux")
}
