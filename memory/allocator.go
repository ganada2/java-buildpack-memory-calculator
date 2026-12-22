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
	"fmt"
	"strings"
)

const (
	// DefaultStackSize is the standard 64-bit HotSpot thread stack size (1 MiB).
	DefaultStackSize int64 = 1 * Mega

	// Empirical Metaspace model: 5800 bytes/class + 14 MB fixed base overhead.
	metaspaceBytesPerClass int64 = 5800
	metaspaceBaseBytes     int64 = 14000000

	// AOT Cache / AppCDS maps shared class metadata read-only, reducing private writable Metaspace.
	aotMetaspaceDiscount = 0.90
)

// Config holds all resolved inputs for a JDK 21/25 + Spring Boot memory calculation.
type Config struct {
	JDK             JDKVersion
	Profile         Profile
	GC              GCStrategy
	TotalMemory     MemSize
	MemorySource    string
	HeadRoomPercent float64 // < 0 means use GC-based default
	Threads         int     // <= 0 means use profile default
	LoadedClasses   int     // <= 0 means use profile default (or ClassCount)
	ClassCount      *ClassCountResult
	XmsRatio        float64 // 0 disables -Xms; (0, 1] sets -Xms = Xmx * XmsRatio
	CompactHeaders  bool    // JDK 25 JEP 519 (-XX:+UseCompactObjectHeaders)
	EmitGCFlags     bool    // Emit explicit GC flags unless user already set one
}

// Breakdown contains the full memory allocation breakdown for -explain reporting and inspection.
type Breakdown struct {
	JDK                 JDKVersion
	Profile             Profile
	EffectiveGC         GCStrategy
	TotalMemory         MemSize
	MemorySource        string
	HeadRoomPercent     float64
	HeadRoomMemory      MemSize
	AvailableMemory     MemSize
	LoadedClasses       int
	ClassSource         string
	Threads             int
	ThreadSource        string
	StackSize           MemSize
	TotalStackMemory    MemSize
	MaxMetaspaceSize    MemSize
	ReservedCodeCache   MemSize
	MaxDirectMemorySize MemSize
	MaxHeapSize         MemSize
	InitialHeapSize     MemSize
	HeapSkippedByRAM    bool
	CompactHeaders      bool
	AOTOrCDSDetected    bool
	Hints               []string
}

// Allocator computes JVM memory flags for JDK 21/25 Spring Boot applications.
type Allocator struct {
	vmOptions *VmOptions
	breakdown Breakdown
}

// NewAllocator creates an Allocator with parsed user VM options.
func NewAllocator(vmOptions *VmOptions) *Allocator {
	return &Allocator{
		vmOptions: vmOptions,
	}
}

// Calculate computes all missing JVM memory options and populates the Breakdown.
func (a *Allocator) Calculate(cfg Config) error {
	if cfg.TotalMemory.LessThan(MemSize(Kilo)) {
		return fmt.Errorf("too little memory to allocate: %s", cfg.TotalMemory)
	}
	if cfg.CompactHeaders && cfg.JDK < JDK25 {
		return fmt.Errorf("compact object headers (-XX:+UseCompactObjectHeaders, JEP 519) requires JDK 25")
	}
	if cfg.XmsRatio < 0 || cfg.XmsRatio > 1 {
		return fmt.Errorf("xms-ratio must be between 0.0 and 1.0, got %.2f", cfg.XmsRatio)
	}

	effectiveGC := ResolveGC(cfg.GC, a.vmOptions, cfg.Profile, cfg.TotalMemory)

	headRoomPct := cfg.HeadRoomPercent
	if headRoomPct < 0 {
		headRoomPct = DefaultHeadRoomPercent(effectiveGC)
	}
	if headRoomPct < 0 || headRoomPct >= 100 {
		return fmt.Errorf("headroom must be in [0, 100), got %.2f", headRoomPct)
	}

	headRoomMem := cfg.TotalMemory.Scale(headRoomPct / 100.0)
	availableMem := cfg.TotalMemory.Subtract(headRoomMem)
	if availableMem.LessThan(MemSize(Kilo)) {
		return fmt.Errorf("too little memory remaining after %.1f%% headroom: %s", headRoomPct, availableMem)
	}

	// Resolve loaded classes
	loadedClasses := cfg.LoadedClasses
	classSource := "flag (-loaded-classes)"
	if loadedClasses <= 0 {
		if cfg.ClassCount != nil {
			loadedClasses = cfg.ClassCount.EstimatedLoaded
			classSource = fmt.Sprintf("scanned %s (%d files * %.0f%% + %d JDK base)",
				cfg.ClassCount.Path, cfg.ClassCount.TotalClassFiles, cfg.ClassCount.LoadFactor*100, cfg.ClassCount.BaseJDKClasses)
		} else {
			loadedClasses = DefaultLoadedClasses(cfg.Profile)
			classSource = fmt.Sprintf("profile default (%s)", cfg.Profile)
		}
	}

	// Resolve platform thread count
	threads := cfg.Threads
	threadSource := "flag (-threads)"
	if threads <= 0 {
		threads = DefaultThreads(cfg.Profile, cfg.JDK, cfg.TotalMemory)
		threadSource = fmt.Sprintf("profile default (%s, JDK %d)", cfg.Profile, cfg.JDK)
	}

	// 1. Direct Memory
	if !a.vmOptions.IsPresent(MaxDirectMemorySize) {
		a.vmOptions.SetMemOpt(MaxDirectMemorySize, DefaultDirectMemory(cfg.Profile, cfg.TotalMemory))
	}

	// 2. Metaspace
	if !a.vmOptions.IsPresent(MaxMetaspaceSize) {
		meta := NewMemSize(metaspaceBytesPerClass).Scale(float64(loadedClasses)).Add(NewMemSize(metaspaceBaseBytes))
		if a.vmOptions.HasAOTOrCDS() {
			meta = meta.Scale(aotMetaspaceDiscount)
		}
		a.vmOptions.SetMemOpt(MaxMetaspaceSize, meta)
	}

	// 3. Reserved Code Cache
	if !a.vmOptions.IsPresent(ReservedCodeCacheSize) {
		a.vmOptions.SetMemOpt(ReservedCodeCacheSize, DefaultCodeCacheSize(cfg.TotalMemory))
	}

	// 4. Thread Stack Size & Heap (-Xmx / -Xms)
	heapSkippedByRAM := false
	var stackSize MemSize
	if a.vmOptions.IsPresent(StackSize) {
		stackSize = a.vmOptions.MemOpt(StackSize)
	} else {
		stackSize = NewMemSize(DefaultStackSize)
	}
	totalStackMem := stackSize.Scale(float64(threads))

	if !a.vmOptions.IsPresent(MaxHeapSize) {
		if a.vmOptions.HasRAMPercentage() {
			heapSkippedByRAM = true
		} else {
			if !a.vmOptions.IsPresent(StackSize) {
				a.vmOptions.SetMemOpt(StackSize, stackSize)
			}

			nonHeap := a.vmOptions.MemOpt(MaxDirectMemorySize).
				Add(a.vmOptions.MemOpt(MaxMetaspaceSize)).
				Add(a.vmOptions.MemOpt(ReservedCodeCacheSize)).
				Add(totalStackMem)

			maxHeap := availableMem.Subtract(nonHeap)
			if maxHeap.LessThan(MemSizeZero) {
				optsCopy := a.vmOptions.Copy()
				optsCopy.ClearMemOpt(StackSize)
				return fmt.Errorf(
					"insufficient memory remaining for heap: available %s (total %s minus %.1f%% headroom) is less than non-heap allocation %s (%s, %s%s * %d threads)",
					availableMem, cfg.TotalMemory, headRoomPct, nonHeap, optsCopy.String(), switches[StackSize], stackSize, threads,
				)
			}
			a.vmOptions.SetMemOpt(MaxHeapSize, maxHeap)
		}
	}

	// 5. Initial Heap (-Xms) if requested
	if cfg.XmsRatio > 0 && !a.vmOptions.IsPresent(InitialHeapSize) && !a.vmOptions.HasRAMPercentage() && a.vmOptions.IsPresent(MaxHeapSize) {
		xms := a.vmOptions.MemOpt(MaxHeapSize).Scale(cfg.XmsRatio)
		a.vmOptions.SetMemOpt(InitialHeapSize, xms)
	}

	// 6. GC flags (emit only if requested and user didn't specify a GC flag)
	if cfg.EmitGCFlags && a.vmOptions.DetectedGC() == "" {
		for _, f := range GCFlags(effectiveGC, cfg.JDK) {
			a.vmOptions.AddCalculatedFlag(f)
		}
	}

	// 7. JDK 25 Compact Object Headers (JEP 519)
	compactEnabled := cfg.CompactHeaders || a.vmOptions.HasCompactObjectHeaders()
	if cfg.CompactHeaders && cfg.JDK >= JDK25 {
		a.vmOptions.AddCalculatedFlag("-XX:+UseCompactObjectHeaders")
	}

	// Build breakdown & tuning hints
	maxHeap := a.vmOptions.MemOpt(MaxHeapSize)
	hints := buildHints(cfg, effectiveGC, compactEnabled, totalStackMem, maxHeap, heapSkippedByRAM)

	a.breakdown = Breakdown{
		JDK:                 cfg.JDK,
		Profile:             cfg.Profile,
		EffectiveGC:         effectiveGC,
		TotalMemory:         cfg.TotalMemory,
		MemorySource:        cfg.MemorySource,
		HeadRoomPercent:     headRoomPct,
		HeadRoomMemory:      headRoomMem,
		AvailableMemory:     availableMem,
		LoadedClasses:       loadedClasses,
		ClassSource:         classSource,
		Threads:             threads,
		ThreadSource:        threadSource,
		StackSize:           stackSize,
		TotalStackMemory:    totalStackMem,
		MaxMetaspaceSize:    a.vmOptions.MemOpt(MaxMetaspaceSize),
		ReservedCodeCache:   a.vmOptions.MemOpt(ReservedCodeCacheSize),
		MaxDirectMemorySize: a.vmOptions.MemOpt(MaxDirectMemorySize),
		MaxHeapSize:         maxHeap,
		InitialHeapSize:     a.vmOptions.MemOpt(InitialHeapSize),
		HeapSkippedByRAM:    heapSkippedByRAM,
		CompactHeaders:      compactEnabled,
		AOTOrCDSDetected:    a.vmOptions.HasAOTOrCDS(),
		Hints:               hints,
	}

	return nil
}

func buildHints(cfg Config, gc GCStrategy, compactEnabled bool, totalStackMem, maxHeap MemSize, heapSkipped bool) []string {
	var hints []string

	if cfg.Profile == ProfileMVC && totalStackMem.DividedBy(cfg.TotalMemory) > 0.20 {
		hints = append(hints, fmt.Sprintf(
			"Thread stacks consume %.1f%% of total memory (%s). Consider enabling Spring Boot Virtual Threads (-profile=virtual-threads) or tuning -Xss512K.",
			totalStackMem.DividedBy(cfg.TotalMemory)*100, totalStackMem.HumanString(),
		))
	}

	if gc == GCZGC && !heapSkipped && maxHeap.LessThan(NewMemSize(512*Mega)) {
		hints = append(hints, "Generational ZGC typically performs best with at least 512 MiB heap; consider -gc=g1 or -gc=serial for small containers.")
	}

	if cfg.JDK == JDK25 && !compactEnabled {
		hints = append(hints, "Running on JDK 25: consider -compact-headers (-XX:+UseCompactObjectHeaders, JEP 519) to reduce heap footprint by 10-20%.")
	}

	if heapSkipped {
		hints = append(hints, "User supplied a *RAMPercentage flag in -vm-options; -Xmx calculation was skipped to avoid conflicting heap flags.")
	}

	return hints
}

// String returns the calculated JVM flags suitable for passing directly to JAVA_OPTS / JAVA_TOOL_OPTIONS.
func (a *Allocator) String() string {
	return a.vmOptions.DeltaString()
}

// Breakdown returns the detailed memory allocation breakdown.
func (a *Allocator) Breakdown() Breakdown {
	return a.breakdown
}

// FormatExplain renders a human-readable memory breakdown table.
func (b Breakdown) FormatExplain() string {
	var sb strings.Builder
	pct := func(ms MemSize) float64 {
		if b.TotalMemory == 0 {
			return 0
		}
		return ms.DividedBy(b.TotalMemory) * 100
	}

	sb.WriteString("============================================================\n")
	sb.WriteString(fmt.Sprintf(" JVM Memory Calculation Report (JDK %d | Spring Boot: %s)\n", b.JDK, b.Profile))
	sb.WriteString("============================================================\n")
	sb.WriteString(fmt.Sprintf(" Total Memory   : %s (%s)\n", b.TotalMemory.HumanString(), b.MemorySource))
	sb.WriteString(fmt.Sprintf(" Effective GC   : %s\n", b.EffectiveGC))
	sb.WriteString(fmt.Sprintf(" Loaded Classes : %d (%s)\n", b.LoadedClasses, b.ClassSource))
	sb.WriteString(fmt.Sprintf(" Platform Thds  : %d (%s)\n", b.Threads, b.ThreadSource))
	if b.CompactHeaders {
		sb.WriteString(" Compact Hdrs   : enabled (-XX:+UseCompactObjectHeaders, JEP 519)\n")
	}
	if b.AOTOrCDSDetected {
		sb.WriteString(" AOT/CDS Cache  : detected (10% private Metaspace discount applied)\n")
	}
	sb.WriteString("------------------------------------------------------------\n")
	sb.WriteString(fmt.Sprintf(" %-22s %12s  (%5.1f%%)\n", "Region", "Size", 100.0))
	sb.WriteString("------------------------------------------------------------\n")
	if b.HeapSkippedByRAM {
		sb.WriteString(fmt.Sprintf(" %-22s %12s\n", "Heap (-Xmx)", "delegated"))
	} else {
		sb.WriteString(fmt.Sprintf(" %-22s %12s  (%5.1f%%)\n", "Max Heap (-Xmx)", b.MaxHeapSize.HumanString(), pct(b.MaxHeapSize)))
		if b.InitialHeapSize > 0 {
			sb.WriteString(fmt.Sprintf(" %-22s %12s  (%5.1f%%)\n", "Initial Heap (-Xms)", b.InitialHeapSize.HumanString(), pct(b.InitialHeapSize)))
		}
	}
	sb.WriteString(fmt.Sprintf(" %-22s %12s  (%5.1f%%)\n", "Metaspace", b.MaxMetaspaceSize.HumanString(), pct(b.MaxMetaspaceSize)))
	sb.WriteString(fmt.Sprintf(" %-22s %12s  (%5.1f%%)\n", "Code Cache", b.ReservedCodeCache.HumanString(), pct(b.ReservedCodeCache)))
	sb.WriteString(fmt.Sprintf(" %-22s %12s  (%5.1f%%)\n", "Direct Memory", b.MaxDirectMemorySize.HumanString(), pct(b.MaxDirectMemorySize)))
	sb.WriteString(fmt.Sprintf(" %-22s %12s  (%5.1f%%)  [%s x %d]\n", "Thread Stacks", b.TotalStackMemory.HumanString(), pct(b.TotalStackMemory), b.StackSize, b.Threads))
	sb.WriteString(fmt.Sprintf(" %-22s %12s  (%5.1f%%)  [JVM/GC/OS native]\n", "Headroom", b.HeadRoomMemory.HumanString(), b.HeadRoomPercent))
	sb.WriteString("============================================================\n")

	if len(b.Hints) > 0 {
		sb.WriteString(" Tuning Hints:\n")
		for _, h := range b.Hints {
			sb.WriteString("  * " + h + "\n")
		}
		sb.WriteString("============================================================\n")
	}

	return sb.String()
}
