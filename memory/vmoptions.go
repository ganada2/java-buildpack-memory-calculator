// Copyright (c) 2015-2018 the original author or authors.
// Copyright (c) 2026 contributors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package memory

import (
	"strings"
)

// MemoryType identifies a JVM memory flag managed by the calculator.
type MemoryType int

const (
	InitialHeapSize MemoryType = iota
	MaxHeapSize
	StackSize
	ReservedCodeCacheSize
	MaxDirectMemorySize
	MaxMetaspaceSize
	MemoryTypeLimit // sentinel for iteration
)

var switches = map[MemoryType]string{
	InitialHeapSize:       "-Xms",
	MaxHeapSize:           "-Xmx",
	StackSize:             "-Xss",
	ReservedCodeCacheSize: "-XX:ReservedCodeCacheSize=",
	MaxDirectMemorySize:   "-XX:MaxDirectMemorySize=",
	MaxMetaspaceSize:      "-XX:MaxMetaspaceSize=",
}

// SwitchName returns the JVM switch prefix for a MemoryType.
func SwitchName(mt MemoryType) string {
	return switches[mt]
}

// VmOptions tracks user-supplied and calculator-derived JVM options.
type VmOptions struct {
	memOpts        map[MemoryType]MemSize
	memOptPresent  map[MemoryType]bool
	memOptWasRaw   map[MemoryType]bool
	rawExtraFlags  map[string]bool
	calcExtraFlags []string
	detectedGC     GCStrategy
	hasRAMPercent  bool
	hasAOTOrCDS    bool
	hasCompactHdrs bool
}

// NewVmOptions parses a whitespace-separated JVM options string (e.g. JAVA_OPTS / JAVA_TOOL_OPTIONS).
func NewVmOptions(rawOpts string) (*VmOptions, error) {
	vm := &VmOptions{
		memOpts:       make(map[MemoryType]MemSize),
		memOptPresent: make(map[MemoryType]bool),
		memOptWasRaw:  make(map[MemoryType]bool),
		rawExtraFlags: make(map[string]bool),
	}

	tokens := strings.Fields(rawOpts)
	for _, token := range tokens {
		vm.rawExtraFlags[token] = true

		// Detect GC flags
		switch token {
		case "-XX:+UseG1GC":
			vm.detectedGC = GCG1
		case "-XX:+UseZGC":
			vm.detectedGC = GCZGC
		case "-XX:+UseSerialGC":
			vm.detectedGC = GCSerial
		case "-XX:+UseParallelGC":
			vm.detectedGC = GCParallel
		case "-XX:+UseShenandoahGC":
			vm.detectedGC = GCShenandoah
		case "-XX:+UseCompactObjectHeaders":
			vm.hasCompactHdrs = true
		}

		// Detect RAM percentage flags that control heap sizing
		if strings.HasPrefix(token, "-XX:MaxRAMPercentage=") ||
			strings.HasPrefix(token, "-XX:InitialRAMPercentage=") ||
			strings.HasPrefix(token, "-XX:MinRAMPercentage=") {
			vm.hasRAMPercent = true
		}

		// Detect AOT Cache (JDK 24/25) or AppCDS flags
		if strings.HasPrefix(token, "-XX:AOTCache=") ||
			strings.HasPrefix(token, "-XX:SharedArchiveFile=") {
			vm.hasAOTOrCDS = true
		}

		// Parse memory switches (last occurrence wins, matching HotSpot behavior)
		for mt, sw := range switches {
			if strings.HasPrefix(token, sw) {
				valStr := token[len(sw):]
				size, err := NewMemSizeFromString(valStr)
				if err != nil {
					return nil, err
				}
				vm.memOpts[mt] = size
				vm.memOptPresent[mt] = true
				vm.memOptWasRaw[mt] = true
			}
		}
	}

	return vm, nil
}

// Copy returns a deep copy of VmOptions.
func (vm *VmOptions) Copy() *VmOptions {
	cp := &VmOptions{
		memOpts:        make(map[MemoryType]MemSize, len(vm.memOpts)),
		memOptPresent:  make(map[MemoryType]bool, len(vm.memOptPresent)),
		memOptWasRaw:   make(map[MemoryType]bool, len(vm.memOptWasRaw)),
		rawExtraFlags:  make(map[string]bool, len(vm.rawExtraFlags)),
		calcExtraFlags: append([]string(nil), vm.calcExtraFlags...),
		detectedGC:     vm.detectedGC,
		hasRAMPercent:  vm.hasRAMPercent,
		hasAOTOrCDS:    vm.hasAOTOrCDS,
		hasCompactHdrs: vm.hasCompactHdrs,
	}
	for k, v := range vm.memOpts {
		cp.memOpts[k] = v
	}
	for k, v := range vm.memOptPresent {
		cp.memOptPresent[k] = v
	}
	for k, v := range vm.memOptWasRaw {
		cp.memOptWasRaw[k] = v
	}
	for k, v := range vm.rawExtraFlags {
		cp.rawExtraFlags[k] = v
	}
	return cp
}

// IsPresent reports whether memoryType has been set (either by user raw options or by calculator),
// correctly returning true even when explicitly set to 0.
func (vm *VmOptions) IsPresent(memoryType MemoryType) bool {
	return vm.memOptPresent[memoryType]
}

// WasRaw reports whether memoryType was explicitly provided by the user.
func (vm *VmOptions) WasRaw(memoryType MemoryType) bool {
	return vm.memOptWasRaw[memoryType]
}

// MemOpt returns the MemSize for memoryType (or MemSizeZero if unset).
func (vm *VmOptions) MemOpt(memoryType MemoryType) MemSize {
	return vm.memOpts[memoryType]
}

// SetMemOpt records a calculated MemSize for memoryType.
func (vm *VmOptions) SetMemOpt(memoryType MemoryType, size MemSize) {
	vm.memOpts[memoryType] = size
	vm.memOptPresent[memoryType] = true
}

// ClearMemOpt removes memoryType from the tracked options.
func (vm *VmOptions) ClearMemOpt(memoryType MemoryType) {
	delete(vm.memOpts, memoryType)
	delete(vm.memOptPresent, memoryType)
	delete(vm.memOptWasRaw, memoryType)
}

// AddCalculatedFlag adds a non-memory JVM flag (e.g. GC flag or CompactObjectHeaders)
// if the user did not already supply it in raw options.
func (vm *VmOptions) AddCalculatedFlag(flag string) {
	if vm.rawExtraFlags[flag] {
		return
	}
	for _, existing := range vm.calcExtraFlags {
		if existing == flag {
			return
		}
	}
	vm.calcExtraFlags = append(vm.calcExtraFlags, flag)
}

// DetectedGC returns the GC strategy detected from user-provided raw options, or empty string if none.
func (vm *VmOptions) DetectedGC() GCStrategy {
	return vm.detectedGC
}

// HasRAMPercentage reports whether the user specified any *RAMPercentage flag.
func (vm *VmOptions) HasRAMPercentage() bool {
	return vm.hasRAMPercent
}

// HasAOTOrCDS reports whether the user specified -XX:AOTCache or -XX:SharedArchiveFile.
func (vm *VmOptions) HasAOTOrCDS() bool {
	return vm.hasAOTOrCDS
}

// HasCompactObjectHeaders reports whether the user specified -XX:+UseCompactObjectHeaders.
func (vm *VmOptions) HasCompactObjectHeaders() bool {
	return vm.hasCompactHdrs
}

// DeltaString returns only the options calculated by the tool (excluding user-supplied raw options)
// in deterministic order, space-separated.
func (vm *VmOptions) DeltaString() string {
	parts := make([]string, 0, int(MemoryTypeLimit)+len(vm.calcExtraFlags))
	for k := MemoryType(0); k < MemoryTypeLimit; k++ {
		if !vm.memOptPresent[k] || vm.memOptWasRaw[k] {
			continue
		}
		parts = append(parts, switches[k]+vm.memOpts[k].String())
	}
	parts = append(parts, vm.calcExtraFlags...)
	return strings.Join(parts, " ")
}

// String returns a human-readable comma-separated list of all tracked memory options in fixed order.
func (vm *VmOptions) String() string {
	parts := make([]string, 0, int(MemoryTypeLimit))
	for k := MemoryType(0); k < MemoryTypeLimit; k++ {
		if !vm.memOptPresent[k] {
			continue
		}
		parts = append(parts, switches[k]+vm.memOpts[k].String())
	}
	return strings.Join(parts, ", ")
}
