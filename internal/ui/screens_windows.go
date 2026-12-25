package ui

import (
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	getDisplayConfigBufferSizes = user32.NewProc("GetDisplayConfigBufferSizes")
	queryDisplayConfig          = user32.NewProc("QueryDisplayConfig")
	displayConfigGetDeviceInfo  = user32.NewProc("DisplayConfigGetDeviceInfo")
)

// The names are asked for every second, but hardly ever change.
var known struct {
	sync.Mutex
	at          time.Time
	devices     []string
	screenNames []string
}

// screenNames turns names such as \\.\DISPLAY1 into what the screens call themselves.
func screenNames(devices []string) []string {
	known.Lock()
	defer known.Unlock()
	if slices.Equal(devices, known.devices) && time.Since(known.at) < time.Minute {
		return known.screenNames
	}
	monitors, names := monitorNames(), []string{}
	for _, d := range devices {
		n := monitors[d]
		if n == "" { // a laptop's own screen often has none
			n = strings.TrimPrefix(d, `\\.\`)
		}
		names = append(names, n)
	}
	if len(monitors) > 0 {
		known.at, known.devices, known.screenNames = time.Now(), slices.Clone(devices), names
	}
	return names
}

// These are DISPLAYCONFIG_PATH_INFO and what DisplayConfigGetDeviceInfo fills in.
type (
	displaySource struct {
		adapter         [2]uint32
		id, mode, flags uint32
	}
	displayTarget struct {
		adapter                           [2]uint32
		id, mode, tech, rotation, scaling uint32
		refresh                           [2]uint32
		scanLines, available, flags       uint32
	}
	displayPath struct {
		source displaySource
		target displayTarget
		flags  uint32
	}
	displayHeader struct {
		kind, size uint32
		adapter    [2]uint32
		id         uint32
	}
	sourceName struct {
		displayHeader
		device [32]uint16
	}
	targetName struct {
		displayHeader
		flags, tech  uint32
		maker, model uint16
		connector    uint32
		name         [64]uint16
		path         [128]uint16
	}
)

// monitorNames maps device names to monitor names. It is empty if Windows doesn't say.
func monitorNames() map[string]string {
	const onlyActive = 2
	var paths, modes uint32
	if r, _, _ := getDisplayConfigBufferSizes.Call(onlyActive, uintptr(unsafe.Pointer(&paths)), uintptr(unsafe.Pointer(&modes))); r != 0 || paths == 0 || modes == 0 {
		return nil
	}
	path, mode := make([]displayPath, paths), make([][8]uint64, modes) // the modes aren't used, but have to go somewhere
	if r, _, _ := queryDisplayConfig.Call(onlyActive, uintptr(unsafe.Pointer(&paths)), uintptr(unsafe.Pointer(&path[0])),
		uintptr(unsafe.Pointer(&modes)), uintptr(unsafe.Pointer(&mode[0])), 0); r != 0 {
		return nil
	}
	names := map[string]string{}
	for _, p := range path[:paths] {
		s := sourceName{displayHeader: displayHeader{kind: 1, adapter: p.source.adapter, id: p.source.id}}
		s.size = uint32(unsafe.Sizeof(s))
		t := targetName{displayHeader: displayHeader{kind: 2, adapter: p.target.adapter, id: p.target.id}}
		t.size = uint32(unsafe.Sizeof(t))
		if r, _, _ := displayConfigGetDeviceInfo.Call(uintptr(unsafe.Pointer(&s))); r != 0 {
			continue
		}
		if r, _, _ := displayConfigGetDeviceInfo.Call(uintptr(unsafe.Pointer(&t))); r != 0 {
			continue
		}
		names[syscall.UTF16ToString(s.device[:])] = syscall.UTF16ToString(t.name[:])
	}
	return names
}
