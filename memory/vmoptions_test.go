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
	"testing"

	"github.com/ganada2/java-buildpack-memory-calculator/memory"
)

func TestVmOptions_ParsingAndZeroPresence(t *testing.T) {
	// Multiple whitespace, tabs, and explicit 0 values must all be recognized properly.
	raw := "  -XX:MaxDirectMemorySize=0\t-Xmx512M   -Xms256M  -XX:+UseZGC -XX:+UseCompactObjectHeaders -XX:AOTCache=app.aot "
	opts, err := memory.NewVmOptions(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !opts.IsPresent(memory.MaxDirectMemorySize) {
		t.Errorf("expected MaxDirectMemorySize=0 to be marked present")
	}
	if !opts.WasRaw(memory.MaxDirectMemorySize) {
		t.Errorf("expected MaxDirectMemorySize=0 to be marked raw")
	}
	if opts.MemOpt(memory.MaxDirectMemorySize) != memory.MemSizeZero {
		t.Errorf("expected MaxDirectMemorySize=0, got %v", opts.MemOpt(memory.MaxDirectMemorySize))
	}
	if opts.MemOpt(memory.MaxHeapSize) != memory.NewMemSize(512*memory.Mega) {
		t.Errorf("expected MaxHeapSize=512M, got %v", opts.MemOpt(memory.MaxHeapSize))
	}
	if opts.MemOpt(memory.InitialHeapSize) != memory.NewMemSize(256*memory.Mega) {
		t.Errorf("expected InitialHeapSize=256M, got %v", opts.MemOpt(memory.InitialHeapSize))
	}
	if opts.DetectedGC() != memory.GCZGC {
		t.Errorf("expected DetectedGC=zgc, got %q", opts.DetectedGC())
	}
	if !opts.HasCompactObjectHeaders() {
		t.Errorf("expected HasCompactObjectHeaders=true")
	}
	if !opts.HasAOTOrCDS() {
		t.Errorf("expected HasAOTOrCDS=true")
	}
	if opts.DeltaString() != "" {
		t.Errorf("expected empty DeltaString for raw-only options, got %q", opts.DeltaString())
	}
}

func TestVmOptions_DuplicateLastWins(t *testing.T) {
	opts, err := memory.NewVmOptions("-Xmx256M -Xmx1G")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if opts.MemOpt(memory.MaxHeapSize) != memory.NewMemSize(1*memory.Giga) {
		t.Errorf("expected last -Xmx (1G) to win, got %v", opts.MemOpt(memory.MaxHeapSize))
	}
}

func TestVmOptions_RAMPercentageDetection(t *testing.T) {
	opts, err := memory.NewVmOptions("-XX:MaxRAMPercentage=75.0")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !opts.HasRAMPercentage() {
		t.Errorf("expected HasRAMPercentage=true")
	}
}

func TestVmOptions_AddCalculatedFlagDeduplicates(t *testing.T) {
	opts, err := memory.NewVmOptions("-XX:+UseG1GC")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	opts.AddCalculatedFlag("-XX:+UseG1GC") // already raw, must not be emitted
	opts.AddCalculatedFlag("-XX:+UseCompactObjectHeaders")
	opts.AddCalculatedFlag("-XX:+UseCompactObjectHeaders") // duplicate

	if got := opts.DeltaString(); got != "-XX:+UseCompactObjectHeaders" {
		t.Errorf("DeltaString() = %q, want '-XX:+UseCompactObjectHeaders'", got)
	}
}

func TestVmOptions_InvalidSizeReturnsError(t *testing.T) {
	if _, err := memory.NewVmOptions("-XmxBAD"); err == nil {
		t.Errorf("expected error for invalid -XmxBAD")
	}
}
