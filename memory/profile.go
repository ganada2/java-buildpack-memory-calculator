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

import "fmt"

// JDKVersion identifies the target LTS JDK version.
type JDKVersion int

const (
	JDK21 JDKVersion = 21
	JDK25 JDKVersion = 25
)

// ParseJDKVersion validates and returns a supported JDKVersion.
func ParseJDKVersion(v int) (JDKVersion, error) {
	switch JDKVersion(v) {
	case JDK21:
		return JDK21, nil
	case JDK25:
		return JDK25, nil
	default:
		return 0, fmt.Errorf("unsupported JDK version %d: supported versions are 21 and 25", v)
	}
}

// Profile identifies a Spring Boot workload profile.
type Profile string

const (
	ProfileMVC            Profile = "mvc"
	ProfileVirtualThreads Profile = "virtual-threads"
	ProfileWebFlux        Profile = "webflux"
	ProfileBatch          Profile = "batch"
)

// ParseProfile validates and returns a Profile.
func ParseProfile(s string) (Profile, error) {
	switch Profile(s) {
	case ProfileMVC, ProfileVirtualThreads, ProfileWebFlux, ProfileBatch:
		return Profile(s), nil
	default:
		return "", fmt.Errorf("invalid profile '%s': must be one of 'mvc', 'virtual-threads', 'webflux', 'batch'", s)
	}
}

// GCStrategy identifies the garbage collector strategy.
type GCStrategy string

const (
	GCAuto       GCStrategy = "auto"
	GCG1         GCStrategy = "g1"
	GCZGC        GCStrategy = "zgc"
	GCSerial     GCStrategy = "serial"
	GCParallel   GCStrategy = "parallel"
	GCShenandoah GCStrategy = "shenandoah"
)

// ParseGCStrategy validates and returns a GCStrategy.
func ParseGCStrategy(s string) (GCStrategy, error) {
	switch GCStrategy(s) {
	case GCAuto, GCG1, GCZGC, GCSerial, GCParallel:
		return GCStrategy(s), nil
	default:
		return "", fmt.Errorf("invalid GC strategy '%s': must be one of 'auto', 'g1', 'zgc', 'serial', 'parallel'", s)
	}
}

// DefaultThreads returns the recommended platform thread count for the profile, JDK version, and container size.
func DefaultThreads(profile Profile, jdk JDKVersion, totalMemory MemSize) int {
	switch profile {
	case ProfileVirtualThreads:
		// Virtual thread stacks live on the Java heap; only platform threads
		// (carrier threads, I/O pollers, GC, DB pool) consume native -Xss stacks.
		// JDK 25 (JEP 491) eliminates synchronized pinning, reducing spare carrier threads.
		if jdk == JDK25 {
			return 50
		}
		return 60
	case ProfileWebFlux:
		// Reactor Netty event-loop model uses far fewer platform threads than Tomcat MVC.
		return 80
	case ProfileBatch:
		return 50
	case ProfileMVC:
		fallthrough
	default:
		// Scale Tomcat MVC default platform threads sensibly for small containers.
		switch {
		case totalMemory <= NewMemSize(512*Mega):
			return 100
		case totalMemory <= NewMemSize(2*Giga):
			return 200
		default:
			return 250
		}
	}
}

// DefaultLoadedClasses returns a realistic baseline class count for Spring Boot 3.x/4.x applications
// when neither -loaded-classes nor -app-path is provided.
func DefaultLoadedClasses(profile Profile) int {
	switch profile {
	case ProfileWebFlux:
		return 15000
	case ProfileBatch:
		return 12000
	case ProfileMVC, ProfileVirtualThreads:
		fallthrough
	default:
		return 16000
	}
}

// DefaultDirectMemory returns the recommended -XX:MaxDirectMemorySize for the profile and container size.
func DefaultDirectMemory(profile Profile, totalMemory MemSize) MemSize {
	switch profile {
	case ProfileWebFlux:
		// Reactor Netty relies heavily on off-heap pooled DirectByteBuffers.
		switch {
		case totalMemory >= NewMemSize(4*Giga):
			return NewMemSize(256 * Mega)
		case totalMemory >= NewMemSize(1*Giga):
			return NewMemSize(128 * Mega)
		default:
			return NewMemSize(64 * Mega)
		}
	case ProfileBatch:
		return NewMemSize(16 * Mega)
	case ProfileMVC, ProfileVirtualThreads:
		fallthrough
	default:
		if totalMemory >= NewMemSize(2*Giga) {
			return NewMemSize(64 * Mega)
		}
		return NewMemSize(32 * Mega)
	}
}

// DefaultCodeCacheSize returns an adaptive -XX:ReservedCodeCacheSize suitable for containerized JDK 21/25.
func DefaultCodeCacheSize(totalMemory MemSize) MemSize {
	switch {
	case totalMemory < NewMemSize(512*Mega):
		return NewMemSize(64 * Mega)
	case totalMemory < NewMemSize(1*Giga):
		return NewMemSize(128 * Mega)
	default:
		return NewMemSize(240 * Mega)
	}
}

// ResolveGC selects the effective GC strategy given user flags, vmOptions, profile, and total memory.
func ResolveGC(requested GCStrategy, vmOpts *VmOptions, profile Profile, totalMemory MemSize) GCStrategy {
	if vmOpts != nil && vmOpts.DetectedGC() != "" {
		return vmOpts.DetectedGC()
	}
	if requested != "" && requested != GCAuto {
		return requested
	}
	if totalMemory <= NewMemSize(512*Mega) {
		return GCSerial
	}
	if profile == ProfileBatch {
		return GCParallel
	}
	return GCG1
}

// DefaultHeadRoomPercent returns the recommended container headroom percentage for the effective GC
// to account for JVM native overhead (GC RSet/CardTable, C2 JIT arenas, Symbol/String tables, glibc arenas).
func DefaultHeadRoomPercent(gc GCStrategy) float64 {
	switch gc {
	case GCZGC:
		return 15.0
	case GCShenandoah:
		return 14.0
	case GCSerial:
		return 8.0
	case GCParallel:
		return 10.0
	case GCG1:
		fallthrough
	default:
		return 12.0
	}
}

// GCFlags returns the JVM flags required to enable the chosen GC on the target JDK version.
func GCFlags(gc GCStrategy, jdk JDKVersion) []string {
	switch gc {
	case GCG1:
		return []string{"-XX:+UseG1GC"}
	case GCZGC:
		// JDK 21 requires -XX:+ZGenerational for Generational ZGC (JEP 439).
		// JDK 25 removed non-generational ZGC (JEP 490), so -XX:+UseZGC alone is generational.
		if jdk == JDK21 {
			return []string{"-XX:+UseZGC", "-XX:+ZGenerational"}
		}
		return []string{"-XX:+UseZGC"}
	case GCSerial:
		return []string{"-XX:+UseSerialGC"}
	case GCParallel:
		return []string{"-XX:+UseParallelGC"}
	default:
		return nil
	}
}
