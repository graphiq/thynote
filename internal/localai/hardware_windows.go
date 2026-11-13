//go:build windows

package localai

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// The display adapters' driver keys. qwMemorySize is the real VRAM (the
// older 32-bit field caps at 4 GB).
const displayClass = `SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`

func osGPU() (string, int64) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, displayClass, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return "", 0
	}
	defer k.Close()
	subs, _ := k.ReadSubKeyNames(-1)
	var best string
	var bestMem int64
	for _, s := range subs {
		if len(s) != 4 { // 0000, 0001, ...; skip "Properties"
			continue
		}
		sk, err := registry.OpenKey(k, s, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		name, _, _ := sk.GetStringValue("DriverDesc")
		mem, _, err := sk.GetIntegerValue("HardwareInformation.qwMemorySize")
		if err != nil {
			if v, _, err2 := sk.GetIntegerValue("HardwareInformation.MemorySize"); err2 == nil {
				mem = v
			}
		}
		sk.Close()
		if int64(mem) > bestMem && !strings.Contains(strings.ToLower(name), "basic display") {
			best, bestMem = name, int64(mem)
		}
	}
	return best, bestMem
}

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

var globalMemoryStatusEx = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

func osMemory() int64 {
	m := memoryStatusEx{Length: uint32(unsafe.Sizeof(memoryStatusEx{}))}
	if r, _, _ := globalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return 0
	}
	return int64(m.TotalPhys)
}

func osCPU() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	name, _, _ := k.GetStringValue("ProcessorNameString")
	return strings.TrimSpace(name)
}
