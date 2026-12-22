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
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

const (
	defaultCgroupV2Path = "/sys/fs/cgroup/memory.max"
	defaultCgroupV1Path = "/sys/fs/cgroup/memory/memory.limit_in_bytes"
	defaultProcMemInfo  = "/proc/meminfo"

	// cgroup v1 reports values close to math.MaxInt64 (e.g., 9223372036854771712) when unlimited.
	// Any limit >= 1 PiB is treated as "unlimited".
	unlimitedThresholdBytes int64 = 1 << 50
)

// MemoryDetector locates available container or host memory.
type MemoryDetector struct {
	CgroupV2Path string
	CgroupV1Path string
	ProcMemInfo  string
}

// DefaultMemoryDetector returns a MemoryDetector configured with standard Linux paths.
func DefaultMemoryDetector() *MemoryDetector {
	return &MemoryDetector{
		CgroupV2Path: defaultCgroupV2Path,
		CgroupV1Path: defaultCgroupV1Path,
		ProcMemInfo:  defaultProcMemInfo,
	}
}

// Detect attempts to determine the total memory available in order:
// 1. cgroup v2 memory.max
// 2. cgroup v1 memory.limit_in_bytes
// 3. /proc/meminfo MemTotal
// It returns the detected MemSize and a human-readable source description.
func (d *MemoryDetector) Detect() (MemSize, string, error) {
	if ms, ok := readCgroupLimit(d.CgroupV2Path); ok {
		return ms, fmt.Sprintf("cgroup v2 (%s)", d.CgroupV2Path), nil
	}

	if ms, ok := readCgroupLimit(d.CgroupV1Path); ok {
		return ms, fmt.Sprintf("cgroup v1 (%s)", d.CgroupV1Path), nil
	}

	if ms, ok := readProcMemInfo(d.ProcMemInfo); ok {
		return ms, fmt.Sprintf("host (%s)", d.ProcMemInfo), nil
	}

	return MemSizeZero, "", fmt.Errorf("unable to auto-detect memory limit from cgroup v2, cgroup v1, or %s; specify -total-memory explicitly", d.ProcMemInfo)
}

func readCgroupLimit(path string) (MemSize, bool) {
	if path == "" {
		return MemSizeZero, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return MemSizeZero, false
	}
	content := strings.TrimSpace(string(data))
	if content == "" || content == "max" {
		return MemSizeZero, false
	}
	val, err := strconv.ParseInt(content, 10, 64)
	if err != nil || val <= 0 || val >= unlimitedThresholdBytes {
		return MemSizeZero, false
	}
	return NewMemSize(val), true
}

func readProcMemInfo(path string) (MemSize, bool) {
	if path == "" {
		return MemSizeZero, false
	}
	f, err := os.Open(path)
	if err != nil {
		return MemSizeZero, false
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "MemTotal:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				kb, err := strconv.ParseInt(fields[1], 10, 64)
				if err == nil && kb > 0 {
					return NewMemSize(kb * Kilo), true
				}
			}
		}
	}
	return MemSizeZero, false
}
