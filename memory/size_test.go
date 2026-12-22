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

func TestNewMemSizeFromString_Valid(t *testing.T) {
	tests := []struct {
		input string
		want  int64
	}{
		{"0", 0},
		{" \t0  ", 0},
		{"1024b", memory.Kilo},
		{"1024B", memory.Kilo},
		{"1k", memory.Kilo},
		{"1K", memory.Kilo},
		{"1Ki", memory.Kilo},
		{"1m", memory.Mega},
		{"512M", 512 * memory.Mega},
		{"512Mi", 512 * memory.Mega},
		{"1g", memory.Giga},
		{"2G", 2 * memory.Giga},
		{"2Gi", 2 * memory.Giga},
		{"1T", memory.Tera},
		{"1Ti", memory.Tera},
		{"-3M", -3 * memory.Mega},
	}

	for _, tc := range tests {
		got, err := memory.NewMemSizeFromString(tc.input)
		if err != nil {
			t.Errorf("NewMemSizeFromString(%q) unexpected error: %v", tc.input, err)
			continue
		}
		if got.Bytes() != tc.want {
			t.Errorf("NewMemSizeFromString(%q) = %d, want %d", tc.input, got.Bytes(), tc.want)
		}
	}
}

func TestNewMemSizeFromString_Invalid(t *testing.T) {
	invalid := []string{"", "   ", "M", "Mi", "512", "512A", "0x24b", "10.24G", "10 24G"}
	for _, input := range invalid {
		got, err := memory.NewMemSizeFromString(input)
		if err == nil {
			t.Errorf("NewMemSizeFromString(%q) expected error, got %v", input, got)
		}
	}
}

func TestMemSizeStringAndHumanString(t *testing.T) {
	if got := memory.MemSizeZero.String(); got != "0" {
		t.Errorf("MemSizeZero.String() = %q, want 0", got)
	}
	if got := memory.NewMemSize(memory.Kilo - 1).String(); got != "0" {
		t.Errorf("(1K-1).String() = %q, want 0", got)
	}
	if got := memory.NewMemSize(memory.Mega).String(); got != "1M" {
		t.Errorf("1M.String() = %q, want 1M", got)
	}
	if got := memory.NewMemSize(2 * memory.Giga).String(); got != "2G" {
		t.Errorf("2G.String() = %q, want 2G", got)
	}
	if got := memory.NewMemSize(memory.Mega - 1).String(); got != "1023K" {
		t.Errorf("(1M-1).String() = %q, want 1023K", got)
	}

	if got := memory.NewMemSize(2 * memory.Giga).HumanString(); got != "2.00 GiB" {
		t.Errorf("2G.HumanString() = %q, want '2.00 GiB'", got)
	}
	if got := memory.NewMemSize(240 * memory.Mega).HumanString(); got != "240.0 MiB" {
		t.Errorf("240M.HumanString() = %q, want '240.0 MiB'", got)
	}
}
