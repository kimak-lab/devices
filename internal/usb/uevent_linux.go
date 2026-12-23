package usb

import (
	"bytes"
	"syscall"
)

// watchUevents sends the SUBSYSTEM of every kernel uevent to the returned
// channel, which is closed once stop is closed. It does not need root: any user
// can join multicast group 1, where the kernel broadcasts uevents.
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
		// Unblocks the pending Recvfrom call.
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
				default: // Drop the event rather than block the socket reader.
				}
			}
		}
	}()
	return out, nil
}

// subsystemOf extracts SUBSYSTEM from a uevent message, which has the form
// "add@/devices/...\0ACTION=add\0SUBSYSTEM=usb\0...".
func subsystemOf(msg []byte) string {
	for field := range bytes.SplitSeq(msg, []byte{0}) {
		if v, ok := bytes.CutPrefix(field, []byte("SUBSYSTEM=")); ok {
			return string(v)
		}
	}
	return ""
}
