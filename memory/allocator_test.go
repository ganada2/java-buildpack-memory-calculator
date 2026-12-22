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

package memory_test

import (
	"strings"
	"testing"

	"github.com/ganada2/java-buildpack-memory-calculator/memory"
)

func TestAllocator_JDK21_SpringBootMVC_2Gi(t *testing.T) {
	vmOpts, err := memory.NewVmOptions("")
	if err != nil {
		t.Fatal(err)
	}
	alloc := memory.NewAllocator(vmOpts)
	err = alloc.Calculate(memory.Config{
		JDK:             memory.JDK21,
		Profile:         memory.ProfileMVC,
		GC:              memory.GCAuto,
		TotalMemory:     memory.NewMemSize(2 * memory.Giga),
		MemorySource:    "flag",
		HeadRoomPercent: -1, // GC-based default (12% for G1)
		EmitGCFlags:     true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	b := alloc.Breakdown()
	if b.EffectiveGC != memory.GCG1 {
		t.Errorf("EffectiveGC = %q, want g1", b.EffectiveGC)
	}
	if b.HeadRoomPercent != 12.0 {
		t.Errorf("HeadRoomPercent = %.1f, want 12.0", b.HeadRoomPercent)
	}
	if b.Threads != 200 {
		t.Errorf("Threads = %d, want 200", b.Threads)
	}
	if b.MaxDirectMemorySize != memory.NewMemSize(64*memory.Mega) {
		t.Errorf("MaxDirectMemorySize = %v, want 64M", b.MaxDirectMemorySize)
	}
	if b.ReservedCodeCache != memory.NewMemSize(240*memory.Mega) {
		t.Errorf("ReservedCodeCache = %v, want 240M", b.ReservedCodeCache)
	}
	if b.MaxHeapSize <= 0 {
		t.Errorf("expected positive MaxHeapSize, got %v", b.MaxHeapSize)
	}

	out := alloc.String()
	for _, expected := range []string{"-Xmx", "-Xss1M", "-XX:ReservedCodeCacheSize=240M", "-XX:MaxDirectMemorySize=64M", "-XX:MaxMetaspaceSize=", "-XX:+UseG1GC"} {
		if !strings.Contains(out, expected) {
			t.Errorf("output %q missing expected flag %q", out, expected)
		}
	}
}

func TestAllocator_VirtualThreadsVsMVC_ReclaimsHeap(t *testing.T) {
	run := func(jdk memory.JDKVersion, profile memory.Profile) memory.Breakdown {
		vmOpts, _ := memory.NewVmOptions("")
		alloc := memory.NewAllocator(vmOpts)
		if err := alloc.Calculate(memory.Config{
			JDK:             jdk,
			Profile:         profile,
			GC:              memory.GCG1,
			TotalMemory:     memory.NewMemSize(2 * memory.Giga),
			HeadRoomPercent: -1,
		}); err != nil {
			t.Fatalf("profile %s failed: %v", profile, err)
		}
		return alloc.Breakdown()
	}

	mvc := run(memory.JDK21, memory.ProfileMVC)
	vt21 := run(memory.JDK21, memory.ProfileVirtualThreads)
	vt25 := run(memory.JDK25, memory.ProfileVirtualThreads)

	if vt21.Threads >= mvc.Threads {
		t.Errorf("expected virtual-threads (%d) < mvc (%d)", vt21.Threads, mvc.Threads)
	}
	if vt21.MaxHeapSize <= mvc.MaxHeapSize {
		t.Errorf("expected virtual-threads heap (%v) > mvc heap (%v)", vt21.MaxHeapSize, mvc.MaxHeapSize)
	}
	// JDK 25 JEP 491 reduces spare carrier threads further than JDK 21
	if vt25.Threads >= vt21.Threads {
		t.Errorf("expected JDK 25 virtual-threads (%d) < JDK 21 virtual-threads (%d)", vt25.Threads, vt21.Threads)
	}
}

func TestAllocator_WebFlux_HighDirectMemory(t *testing.T) {
	vmOpts, _ := memory.NewVmOptions("")
	alloc := memory.NewAllocator(vmOpts)
	if err := alloc.Calculate(memory.Config{
		JDK:             memory.JDK21,
		Profile:         memory.ProfileWebFlux,
		GC:              memory.GCAuto,
		TotalMemory:     memory.NewMemSize(4 * memory.Giga),
		HeadRoomPercent: -1,
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	b := alloc.Breakdown()
	if b.MaxDirectMemorySize != memory.NewMemSize(256*memory.Mega) {
		t.Errorf("WebFlux 4G MaxDirectMemorySize = %v, want 256M", b.MaxDirectMemorySize)
	}
	if b.Threads != 80 {
		t.Errorf("WebFlux Threads = %d, want 80", b.Threads)
	}
}

func TestAllocator_ZGC_JDK21_vs_JDK25(t *testing.T) {
	// JDK 21 must emit both -XX:+UseZGC and -XX:+ZGenerational
	vm21, _ := memory.NewVmOptions("")
	a21 := memory.NewAllocator(vm21)
	if err := a21.Calculate(memory.Config{
		JDK:             memory.JDK21,
		Profile:         memory.ProfileVirtualThreads,
		GC:              memory.GCZGC,
		TotalMemory:     memory.NewMemSize(2 * memory.Giga),
		HeadRoomPercent: -1,
		EmitGCFlags:     true,
	}); err != nil {
		t.Fatal(err)
	}
	out21 := a21.String()
	if !strings.Contains(out21, "-XX:+UseZGC") || !strings.Contains(out21, "-XX:+ZGenerational") {
		t.Errorf("JDK 21 ZGC output %q should contain both -XX:+UseZGC and -XX:+ZGenerational", out21)
	}
	if a21.Breakdown().HeadRoomPercent != 15.0 {
		t.Errorf("ZGC headroom = %.1f, want 15.0", a21.Breakdown().HeadRoomPercent)
	}

	// JDK 25 must emit ONLY -XX:+UseZGC (no obsolete -XX:+ZGenerational)
	vm25, _ := memory.NewVmOptions("")
	a25 := memory.NewAllocator(vm25)
	if err := a25.Calculate(memory.Config{
		JDK:             memory.JDK25,
		Profile:         memory.ProfileVirtualThreads,
		GC:              memory.GCZGC,
		TotalMemory:     memory.NewMemSize(2 * memory.Giga),
		HeadRoomPercent: -1,
		CompactHeaders:  true,
		EmitGCFlags:     true,
	}); err != nil {
		t.Fatal(err)
	}
	out25 := a25.String()
	if !strings.Contains(out25, "-XX:+UseZGC") {
		t.Errorf("JDK 25 ZGC output %q missing -XX:+UseZGC", out25)
	}
	if strings.Contains(out25, "-XX:+ZGenerational") {
		t.Errorf("JDK 25 ZGC output %q must NOT contain removed -XX:+ZGenerational", out25)
	}
	if !strings.Contains(out25, "-XX:+UseCompactObjectHeaders") {
		t.Errorf("JDK 25 CompactHeaders output %q missing -XX:+UseCompactObjectHeaders", out25)
	}
}

func TestAllocator_CompactHeadersRejectedOnJDK21(t *testing.T) {
	vm, _ := memory.NewVmOptions("")
	a := memory.NewAllocator(vm)
	err := a.Calculate(memory.Config{
		JDK:            memory.JDK21,
		Profile:        memory.ProfileMVC,
		GC:             memory.GCG1,
		TotalMemory:    memory.NewMemSize(2 * memory.Giga),
		CompactHeaders: true,
	})
	if err == nil {
		t.Errorf("expected error when enabling compact headers on JDK 21")
	}
}

func TestAllocator_ZeroValueNotOverwritten(t *testing.T) {
	// Regression test for legacy bug where -XX:MaxDirectMemorySize=0 was treated as unset
	// and still subtracted the default direct memory from heap.
	vmZero, _ := memory.NewVmOptions("-XX:MaxDirectMemorySize=0")
	aZero := memory.NewAllocator(vmZero)
	if err := aZero.Calculate(memory.Config{
		JDK:             memory.JDK21,
		Profile:         memory.ProfileWebFlux,
		GC:              memory.GCG1,
		TotalMemory:     memory.NewMemSize(2 * memory.Giga),
		HeadRoomPercent: 10,
	}); err != nil {
		t.Fatal(err)
	}

	vmDefault, _ := memory.NewVmOptions("")
	aDefault := memory.NewAllocator(vmDefault)
	if err := aDefault.Calculate(memory.Config{
		JDK:             memory.JDK21,
		Profile:         memory.ProfileWebFlux,
		GC:              memory.GCG1,
		TotalMemory:     memory.NewMemSize(2 * memory.Giga),
		HeadRoomPercent: 10,
	}); err != nil {
		t.Fatal(err)
	}

	diff := aZero.Breakdown().MaxHeapSize.Subtract(aDefault.Breakdown().MaxHeapSize)
	if diff != memory.NewMemSize(128*memory.Mega) {
		t.Errorf("expected MaxDirectMemorySize=0 to free 128M for heap, got diff %v", diff)
	}
}

func TestAllocator_SmallContainerAdaptiveCodeCacheAndSerialGC(t *testing.T) {
	vm, _ := memory.NewVmOptions("")
	a := memory.NewAllocator(vm)
	if err := a.Calculate(memory.Config{
		JDK:             memory.JDK21,
		Profile:         memory.ProfileVirtualThreads,
		GC:              memory.GCAuto,
		TotalMemory:     memory.NewMemSize(512 * memory.Mega),
		HeadRoomPercent: -1,
		EmitGCFlags:     true,
	}); err != nil {
		t.Fatal(err)
	}

	b := a.Breakdown()
	if b.EffectiveGC != memory.GCSerial {
		t.Errorf("512M auto GC = %q, want serial", b.EffectiveGC)
	}
	if b.ReservedCodeCache != memory.NewMemSize(128*memory.Mega) {
		t.Errorf("512M ReservedCodeCache = %v, want 128M", b.ReservedCodeCache)
	}
	if b.MaxHeapSize <= 0 {
		t.Errorf("expected positive heap on 512M container, got %v", b.MaxHeapSize)
	}
}

func TestAllocator_XmsRatioAndRAMPercentage(t *testing.T) {
	vm, _ := memory.NewVmOptions("")
	a := memory.NewAllocator(vm)
	if err := a.Calculate(memory.Config{
		JDK:             memory.JDK21,
		Profile:         memory.ProfileVirtualThreads,
		GC:              memory.GCG1,
		TotalMemory:     memory.NewMemSize(2 * memory.Giga),
		HeadRoomPercent: 12,
		XmsRatio:        1.0,
	}); err != nil {
		t.Fatal(err)
	}
	if a.Breakdown().InitialHeapSize != a.Breakdown().MaxHeapSize {
		t.Errorf("expected Xms == Xmx for xms-ratio=1.0, got %v vs %v", a.Breakdown().InitialHeapSize, a.Breakdown().MaxHeapSize)
	}

	// When user passes -XX:MaxRAMPercentage, calculator must skip -Xmx and -Xms
	vmRam, _ := memory.NewVmOptions("-XX:MaxRAMPercentage=75.0")
	aRam := memory.NewAllocator(vmRam)
	if err := aRam.Calculate(memory.Config{
		JDK:             memory.JDK21,
		Profile:         memory.ProfileMVC,
		GC:              memory.GCG1,
		TotalMemory:     memory.NewMemSize(2 * memory.Giga),
		HeadRoomPercent: 12,
		XmsRatio:        1.0,
	}); err != nil {
		t.Fatal(err)
	}
	if !aRam.Breakdown().HeapSkippedByRAM {
		t.Errorf("expected HeapSkippedByRAM=true")
	}
	if strings.Contains(aRam.String(), "-Xmx") || strings.Contains(aRam.String(), "-Xms") {
		t.Errorf("output %q should not contain -Xmx or -Xms when MaxRAMPercentage is set", aRam.String())
	}
}

func TestAllocator_AOTCacheDiscountAndExplain(t *testing.T) {
	vmAOT, _ := memory.NewVmOptions("-XX:AOTCache=app.aot")
	aAOT := memory.NewAllocator(vmAOT)
	if err := aAOT.Calculate(memory.Config{
		JDK:             memory.JDK25,
		Profile:         memory.ProfileMVC,
		GC:              memory.GCG1,
		TotalMemory:     memory.NewMemSize(2 * memory.Giga),
		HeadRoomPercent: 12,
	}); err != nil {
		t.Fatal(err)
	}

	vmNoAOT, _ := memory.NewVmOptions("")
	aNoAOT := memory.NewAllocator(vmNoAOT)
	if err := aNoAOT.Calculate(memory.Config{
		JDK:             memory.JDK25,
		Profile:         memory.ProfileMVC,
		GC:              memory.GCG1,
		TotalMemory:     memory.NewMemSize(2 * memory.Giga),
		HeadRoomPercent: 12,
	}); err != nil {
		t.Fatal(err)
	}

	if !aAOT.Breakdown().MaxMetaspaceSize.LessThan(aNoAOT.Breakdown().MaxMetaspaceSize) {
		t.Errorf("expected AOTCache metaspace (%v) < normal metaspace (%v)", aAOT.Breakdown().MaxMetaspaceSize, aNoAOT.Breakdown().MaxMetaspaceSize)
	}

	report := aAOT.Breakdown().FormatExplain()
	if !strings.Contains(report, "JDK 25") || !strings.Contains(report, "AOT/CDS Cache") {
		t.Errorf("explain report missing expected sections:\n%s", report)
	}
}
