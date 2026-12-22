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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ganada2/java-buildpack-memory-calculator/memory"
)

func TestMemoryDetector_CgroupV2(t *testing.T) {
	dir := t.TempDir()
	v2 := filepath.Join(dir, "memory.max")
	if err := os.WriteFile(v2, []byte("2147483648\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	d := &memory.MemoryDetector{CgroupV2Path: v2}
	ms, src, err := d.Detect()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ms != memory.NewMemSize(2*memory.Giga) {
		t.Errorf("got %v, want 2G", ms)
	}
	if !strings.Contains(src, "cgroup v2") {
		t.Errorf("expected cgroup v2 source, got %q", src)
	}
}

func TestMemoryDetector_CgroupV2MaxFallsBackToV1(t *testing.T) {
	dir := t.TempDir()
	v2 := filepath.Join(dir, "memory.max")
	v1 := filepath.Join(dir, "memory.limit_in_bytes")
	if err := os.WriteFile(v2, []byte("max\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(v1, []byte("1073741824\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	d := &memory.MemoryDetector{CgroupV2Path: v2, CgroupV1Path: v1}
	ms, src, err := d.Detect()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ms != memory.NewMemSize(1*memory.Giga) {
		t.Errorf("got %v, want 1G", ms)
	}
	if !strings.Contains(src, "cgroup v1") {
		t.Errorf("expected cgroup v1 source, got %q", src)
	}
}

func TestMemoryDetector_UnlimitedFallsBackToProcMemInfo(t *testing.T) {
	dir := t.TempDir()
	v1 := filepath.Join(dir, "memory.limit_in_bytes")
	meminfo := filepath.Join(dir, "meminfo")
	// Typical cgroup v1 unlimited sentinel value
	if err := os.WriteFile(v1, []byte("9223372036854771712\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(meminfo, []byte("MemTotal:        4194304 kB\nMemFree:         1000000 kB\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	d := &memory.MemoryDetector{
		CgroupV2Path: filepath.Join(dir, "nonexistent"),
		CgroupV1Path: v1,
		ProcMemInfo:  meminfo,
	}
	ms, src, err := d.Detect()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ms != memory.NewMemSize(4*memory.Giga) {
		t.Errorf("got %v, want 4G", ms)
	}
	if !strings.Contains(src, "host") {
		t.Errorf("expected host source, got %q", src)
	}
}

func TestMemoryDetector_AllMissingReturnsError(t *testing.T) {
	dir := t.TempDir()
	d := &memory.MemoryDetector{
		CgroupV2Path: filepath.Join(dir, "missing-v2"),
		CgroupV1Path: filepath.Join(dir, "missing-v1"),
		ProcMemInfo:  filepath.Join(dir, "missing-proc"),
	}
	if _, _, err := d.Detect(); err == nil {
		t.Errorf("expected error when all sources are missing")
	}
}
