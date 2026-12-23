package performance

import (
	"fmt"
	"testing"
	"time"
)

func TestAMD(t *testing.T) {
	sys := newTree(t)
	const dir = "bus/pci/devices/0000:04:00.0/"
	sys.write(dir+"class", "0x030000\n")
	sys.write(dir+"vendor", "0x1002\n")
	sys.write(dir+"device", "0xfffe\n") // not in pci.ids
	sys.link(dir+"driver", "../../../../bus/pci/drivers/amdgpu")
	sys.write(dir+"gpu_busy_percent", "42\n")
	sys.write(dir+"mem_info_vram_used", "1000\n")
	sys.write(dir+"mem_info_vram_total", "4000\n")
	sys.write(dir+"mem_info_gtt_used", "10\n")
	sys.write(dir+"mem_info_gtt_total", "8000\n")
	sys.write(dir+"hwmon/hwmon8/temp1_input", "61000\n")
	// Not a graphics card.
	sys.write("bus/pci/devices/0000:03:00.0/class", "0x028000\n")
	// No driver that can be measured.
	sys.write("bus/pci/devices/0000:05:00.0/class", "0x030200\n")
	sys.link("bus/pci/devices/0000:05:00.0/driver", "../../../../bus/pci/drivers/nouveau")

	devices := findGPUs(sys.dir)
	if len(devices) != 2 {
		t.Fatalf("findGPUs() = %+v, want 2 cards", devices)
	}
	d := devices[0]
	if d.ID != "0000:04:00.0" || d.Vendor != "AMD" || d.Driver != "amdgpu" || !d.Measurable || d.Note != "" || d.Name != "Graphics 1002:fffe" {
		t.Errorf("AMD card = %+v", d.GPU)
	}
	if n := devices[1]; n.Measurable || n.Note == "" {
		t.Errorf("nouveau card = %+v", n.GPU)
	}
	checkPtr(t, "nouveau usage", newGPUReader(devices[1], "").read(time.Unix(1000, 0)).Usage, nil)

	r := newGPUReader(d, "")
	u := r.read(time.Unix(1000, 0))
	checkPtr(t, "usage", u.Usage, ptr(42.0))
	checkPtr(t, "temperature", u.Temperature, ptr(61.0))
	checkPtr(t, "memory used", u.MemoryUsed, ptr(uint64(1000)))
	checkPtr(t, "memory total", u.MemoryTotal, ptr(uint64(4000)))
	checkPtr(t, "shared used", u.SharedUsed, ptr(uint64(10)))
	checkPtr(t, "shared total", u.SharedTotal, ptr(uint64(8000)))

	sys.write(dir+"power/runtime_status", "suspended\n")
	u = r.read(time.Unix(1001, 0))
	if !u.Asleep || u.MemoryUsed != nil {
		t.Errorf("suspended card = %+v, want it left alone", u)
	}
	checkPtr(t, "usage while asleep", u.Usage, ptr(0.0))
}

func TestMarketingName(t *testing.T) {
	for in, want := range map[string]string{
		"TigerLake-LP GT2 [Iris Xe Graphics]": "Iris Xe Graphics",
		"Navi 21":                             "Navi 21",
		"Odd []":                              "Odd []",
		"":                                    "",
	} {
		if got := marketingName(in); got != want {
			t.Errorf("marketingName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIdleGate(t *testing.T) {
	sys := newTree(t)
	sys.write("power/control", "auto\n")
	sys.write("boot_vga", "0\n")
	now := time.Unix(1000, 0)
	count := func(g idleGate, usage float64) int {
		n := 0
		for i := range 60 { // one minute
			at := now.Add(time.Duration(i) * time.Second)
			if g.due(at) {
				n++
				g.record(&usage, at)
			}
		}
		return n
	}
	// Seconds 0 to 9, then 29 and 49.
	if n := count(newIdleGate(sys.dir), 0); n != idleReadings+2 {
		t.Errorf("idle card was read %d times, want %d", n, idleReadings+2)
	}
	if n := count(newIdleGate(sys.dir), 5); n != 60 {
		t.Errorf("busy card was read %d times, want 60", n)
	}
	sys.write("boot_vga", "1\n")
	if n := count(newIdleGate(sys.dir), 0); n != 60 {
		t.Errorf("idle main card was read %d times, want 60", n)
	}
}

func TestParseNvidia(t *testing.T) {
	u := parseNvidia("12, 345, 8192, 51\n")
	checkPtr(t, "usage", u.Usage, ptr(12.0))
	checkPtr(t, "memory used", u.MemoryUsed, ptr(uint64(345<<20)))
	checkPtr(t, "memory total", u.MemoryTotal, ptr(uint64(8192<<20)))
	checkPtr(t, "temperature", u.Temperature, ptr(51.0))

	u = parseNvidia("[N/A], [Not Supported], 2048, 40\n")
	checkPtr(t, "missing usage", u.Usage, nil)
	checkPtr(t, "missing memory", u.MemoryUsed, nil)
	checkPtr(t, "temperature", u.Temperature, ptr(40.0))

	for _, in := range []string{"", "No devices were found\n"} {
		if got := parseNvidia(in); got != (GPUUsage{}) {
			t.Errorf("parseNvidia(%q) = %+v, want no values", in, got)
		}
	}
}

func TestNvidiaReaderDoesNotBlock(t *testing.T) {
	release, started := make(chan struct{}), make(chan struct{}, 10)
	r := &nvidiaReader{query: func(string) GPUUsage {
		started <- struct{}{}
		<-release
		return GPUUsage{Usage: ptr(7.0)}
	}}
	now := time.Unix(1000, 0)
	checkPtr(t, "usage before the first result", r.read(now).Usage, nil)
	<-started
	r.read(now.Add(time.Second))
	if len(started) != 0 {
		t.Error("a second nvidia-smi started while the first was running")
	}
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for r.read(now).Usage == nil {
		if time.Now().After(deadline) {
			t.Fatal("the result never arrived")
		}
		time.Sleep(time.Millisecond)
	}
	checkPtr(t, "usage", r.read(now).Usage, ptr(7.0))
}

func TestFdinfo(t *testing.T) {
	const id = "0000:00:02.0"
	i915 := func(client, device string, render, video uint64) string {
		return fmt.Sprintf("pos:\t0\ndrm-driver:\ti915\ndrm-client-id:\t%s\ndrm-pdev:\t%s\ndrm-total-system0:\t512 KiB\ndrm-engine-render:\t%d ns\ndrm-engine-video:\t%d ns\ndrm-engine-capacity-video:\t2\n",
			client, device, render, video)
	}
	xe := func(client string, busy, total uint64) string {
		return fmt.Sprintf("drm-driver:\txe\ndrm-client-id:\t%s\ndrm-pdev:\t%s\ndrm-cycles-rcs:\t%d\ndrm-total-cycles-rcs:\t%d\n", client, id, busy, total)
	}
	const ms = 1_000_000
	start := time.Unix(1000, 0)

	t.Run("i915", func(t *testing.T) {
		proc := newTree(t)
		r := &fdinfoReader{id: id, proc: proc.dir}
		for _, f := range []struct{ fd, target string }{
			{"10/fd/3", "/dev/dri/renderD128"}, {"10/fd/4", "/dev/dri/renderD128"},
			{"10/fd/5", "/dev/null"}, {"20/fd/7", "/dev/dri/card0"}, {"30/fd/1", "/dev/dri/renderD129"},
		} {
			proc.link(f.fd, f.target)
		}
		proc.write("10/fdinfo/3", i915("1", id, 100*ms, 0))
		proc.write("10/fdinfo/4", i915("1", id, 100*ms, 0)) // the same client
		proc.write("20/fdinfo/7", i915("2", id, 0, 0))
		proc.write("30/fdinfo/1", i915("3", "0000:01:00.0", 0, 0)) // another card
		checkPtr(t, "first usage", r.read(start).Usage, nil)

		proc.write("10/fdinfo/3", i915("1", id, 400*ms, 1000*ms))
		proc.write("10/fdinfo/4", i915("1", id, 400*ms, 1000*ms))
		proc.write("20/fdinfo/7", i915("2", id, 450*ms, 0))
		proc.write("30/fdinfo/1", i915("3", "0000:01:00.0", 1000*ms, 0))
		// Render: 30% + 45%. Video: 100% of one of two engines.
		checkPtr(t, "usage", r.read(start.Add(time.Second)).Usage, ptr(75.0))

		// A client found later has no starting point, so its history is not counted.
		proc.link("40/fd/3", "/dev/dri/renderD128")
		proc.write("40/fdinfo/3", i915("4", id, 9000*ms, 0))
		checkPtr(t, "usage with a new client", r.read(start.Add(6*time.Second)).Usage, ptr(0.0))
		if len(r.clients) != 3 {
			t.Errorf("found %d clients, want 3", len(r.clients))
		}
	})

	t.Run("xe", func(t *testing.T) {
		proc := newTree(t)
		r := &fdinfoReader{id: id, proc: proc.dir}
		proc.link("10/fd/3", "/dev/dri/renderD128")
		proc.write("10/fdinfo/3", xe("1", 1000, 50_000))
		r.read(start)
		proc.write("10/fdinfo/3", xe("1", 3000, 60_000))
		checkPtr(t, "usage", r.read(start.Add(time.Second)).Usage, ptr(20.0))
	})
}
