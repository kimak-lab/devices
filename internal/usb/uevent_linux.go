package usb

import (
	"bytes"
	"syscall"
)

// watchUevents membuka socket NETLINK_KOBJECT_UEVENT dan mengirim nama
// SUBSYSTEM untuk setiap uevent kernel ke channel yang dikembalikan.
// Tidak butuh root: grup multicast 1 (kernel) bisa dibaca semua pengguna.
func watchUevents(stop <-chan struct{}) (<-chan string, error) {
	fd, err := syscall.Socket(syscall.AF_NETLINK, syscall.SOCK_DGRAM|syscall.SOCK_CLOEXEC, syscall.NETLINK_KOBJECT_UEVENT)
	if err != nil {
		return nil, err
	}
	addr := &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK, Groups: 1}
	if err := syscall.Bind(fd, addr); err != nil {
		syscall.Close(fd)
		return nil, err
	}

	out := make(chan string, 32)
	go func() {
		<-stop
		// Shutdown membangunkan Recvfrom yang sedang memblokir.
		syscall.Shutdown(fd, syscall.SHUT_RDWR)
	}()
	go func() {
		defer close(out)
		defer syscall.Close(fd)
		buf := make([]byte, 16*1024)
		for {
			n, _, err := syscall.Recvfrom(fd, buf, 0)
			if err != nil {
				if err == syscall.EINTR {
					continue
				}
				return
			}
			if n == 0 {
				return
			}
			if sub := subsystemOf(buf[:n]); sub != "" {
				select {
				case out <- sub:
				default: // channel penuh: refresh sudah dijadwalkan
				}
			}
		}
	}()
	return out, nil
}

// Pesan uevent: "add@/devices/...\0ACTION=add\0SUBSYSTEM=usb\0...".
func subsystemOf(msg []byte) string {
	for field := range bytes.SplitSeq(msg, []byte{0}) {
		if v, ok := bytes.CutPrefix(field, []byte("SUBSYSTEM=")); ok {
			return string(v)
		}
	}
	return ""
}
