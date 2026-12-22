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
	"math"
	"strconv"
	"strings"
)

// MemSize represents a memory allocation size in bytes.
type MemSize int64

const (
	Byte = 1
	Kilo = 1024 * Byte
	Mega = 1024 * Kilo
	Giga = 1024 * Mega
	Tera = 1024 * Giga
)

// MemSizeZero represents zero bytes.
const MemSizeZero = MemSize(0)

// NewMemSize constructs a MemSize from a byte count.
func NewMemSize(bytes int64) MemSize {
	return MemSize(bytes)
}

// NewMemSizeFromString parses a memory size string such as "512M", "2G", "1024K",
// "512Mi", "2Gi", "1T", "1024B", or "0".
func NewMemSizeFromString(raw string) (MemSize, error) {
	ms := strings.TrimSpace(raw)
	if ms == "" {
		return MemSizeZero, fmt.Errorf("memory size string cannot be empty")
	}
	if ms == "0" {
		return MemSizeZero, nil
	}

	upper := strings.ToUpper(ms)
	var (
		factor int64
		numStr string
	)

	switch {
	case strings.HasSuffix(upper, "TI"):
		factor, numStr = Tera, ms[:len(ms)-2]
	case strings.HasSuffix(upper, "GI"):
		factor, numStr = Giga, ms[:len(ms)-2]
	case strings.HasSuffix(upper, "MI"):
		factor, numStr = Mega, ms[:len(ms)-2]
	case strings.HasSuffix(upper, "KI"):
		factor, numStr = Kilo, ms[:len(ms)-2]
	case strings.HasSuffix(upper, "T"):
		factor, numStr = Tera, ms[:len(ms)-1]
	case strings.HasSuffix(upper, "G"):
		factor, numStr = Giga, ms[:len(ms)-1]
	case strings.HasSuffix(upper, "M"):
		factor, numStr = Mega, ms[:len(ms)-1]
	case strings.HasSuffix(upper, "K"):
		factor, numStr = Kilo, ms[:len(ms)-1]
	case strings.HasSuffix(upper, "B"):
		factor, numStr = Byte, ms[:len(ms)-1]
	default:
		return MemSizeZero, fmt.Errorf("invalid memory size string '%s'", ms)
	}

	num, err := strconv.ParseInt(numStr, 10, 64)
	if err != nil {
		return MemSizeZero, fmt.Errorf("invalid memory size string '%s': %w", ms, err)
	}

	return NewMemSize(num * factor), nil
}

// Bytes returns the size in bytes.
func (ms MemSize) Bytes() int64 {
	return int64(ms)
}

// Kilos returns the size in whole kibibytes.
func (ms MemSize) Kilos() int64 {
	return int64(ms) / Kilo
}

// Megas returns the size in whole mebibytes.
func (ms MemSize) Megas() int64 {
	return int64(ms) / Mega
}

// Gigas returns the size in whole gibibytes.
func (ms MemSize) Gigas() int64 {
	return int64(ms) / Giga
}

// String formats the MemSize as a JVM-compatible size string rounded down to
// whole kibibytes, using the largest exact unit (K, M, G). Less than 1K produces "0".
func (ms MemSize) String() string {
	v := ms.Kilos()
	if v == 0 {
		return "0"
	}

	switch {
	case v%Mega == 0:
		return fmt.Sprintf("%dG", v/Mega)
	case v%Kilo == 0:
		return fmt.Sprintf("%dM", v/Kilo)
	default:
		return fmt.Sprintf("%dK", v)
	}
}

// HumanString formats the MemSize for human-readable reports (e.g., "1.50 GiB", "240.0 MiB").
func (ms MemSize) HumanString() string {
	b := float64(ms)
	abs := math.Abs(b)
	switch {
	case abs >= Tera:
		return fmt.Sprintf("%.2f TiB", b/Tera)
	case abs >= Giga:
		return fmt.Sprintf("%.2f GiB", b/Giga)
	case abs >= Mega:
		return fmt.Sprintf("%.1f MiB", b/Mega)
	case abs >= Kilo:
		return fmt.Sprintf("%.1f KiB", b/Kilo)
	default:
		return fmt.Sprintf("%d B", ms)
	}
}

// LessThan reports whether ms is strictly less than other.
func (ms MemSize) LessThan(other MemSize) bool {
	return ms < other
}

// Add returns the sum of ms and other.
func (ms MemSize) Add(other MemSize) MemSize {
	return ms + other
}

// Subtract returns ms minus other.
func (ms MemSize) Subtract(other MemSize) MemSize {
	return ms - other
}

// Scale multiplies ms by factor, rounding to the nearest byte.
func (ms MemSize) Scale(factor float64) MemSize {
	return MemSize(math.Round(factor * float64(ms)))
}

// Equals reports whether ms equals other.
func (ms MemSize) Equals(other MemSize) bool {
	return ms == other
}

// Empty reports whether ms is zero.
func (ms MemSize) Empty() bool {
	return ms == 0
}

// DividedBy returns the floating-point ratio ms / other.
func (ms MemSize) DividedBy(other MemSize) float64 {
	return float64(ms) / float64(other)
}
