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

package flags

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/ganada2/java-buildpack-memory-calculator/memory"
)

const ExecutableName = "java-buildpack-memory-calculator"

// Options holds validated CLI inputs.
type Options struct {
	Config    memory.Config
	VmOptions string
	Explain   bool
	ShowHelp  bool
}

// Parse parses and validates command-line arguments using the provided FlagSet and MemoryDetector.
func Parse(args []string, detector *memory.MemoryDetector, helpOut io.Writer) (*Options, error) {
	fs := flag.NewFlagSet(ExecutableName, flag.ContinueOnError)
	fs.SetOutput(helpOut)

	var (
		helpFlag        = fs.Bool("help", false, "print description, flags, and usage examples")
		totalMemoryFlag = fs.String("total-memory", "", "total memory available (e.g. '1G', '512Mi', '2Gi'); auto-detected from cgroup/host if omitted")
		jdkFlag         = fs.Int("jdk", int(memory.JDK21), "target JDK LTS version: 21 or 25")
		profileFlag     = fs.String("profile", string(memory.ProfileMVC), "Spring Boot workload profile: 'mvc', 'virtual-threads', 'webflux', or 'batch'")
		gcFlag          = fs.String("gc", string(memory.GCAuto), "GC strategy: 'auto', 'g1', 'zgc', 'serial', or 'parallel'")
		emitGCFlag      = fs.Bool("emit-gc", true, "emit the selected GC flag(s) if no GC flag is present in -vm-options")
		threadsFlag     = fs.Int("threads", 0, "number of platform threads (0 = use profile default)")
		classesFlag     = fs.Int("loaded-classes", 0, "estimated number of loaded classes (0 = scan -app-path or use profile default)")
		appPathFlag     = fs.String("app-path", "", "path to a Spring Boot Fat JAR/WAR, JAR, or unpacked directory to estimate loaded classes")
		loadFactorFlag  = fs.Float64("class-load-factor", memory.DefaultClassLoadFactor, "fraction of classpath .class files expected to load when using -app-path (0.0-1.0]")
		headRoomFlag    = fs.Float64("headroom", -1, "percentage of total memory reserved for JVM/GC/OS native overhead (< 0 = GC-based default)")
		xmsRatioFlag    = fs.Float64("xms-ratio", 0, "ratio of -Xmx to set as -Xms (e.g. 1.0 sets -Xms=-Xmx, 0 disables -Xms)")
		compactHdrsFlag = fs.Bool("compact-headers", false, "enable -XX:+UseCompactObjectHeaders (JDK 25 JEP 519)")
		vmOptionsFlag   = fs.String("vm-options", "", "user-supplied JVM options (e.g. JAVA_OPTS / JAVA_TOOL_OPTIONS)")
		explainFlag     = fs.Bool("explain", false, "print a detailed memory breakdown report to stderr")
	)

	fs.Usage = func() {
		printHelp(fs, helpOut)
	}

	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	if *helpFlag {
		printHelp(fs, helpOut)
		return &Options{ShowHelp: true}, nil
	}

	if len(fs.Args()) != 0 {
		return nil, fmt.Errorf("unexpected positional argument: %s", fs.Args()[0])
	}

	jdk, err := memory.ParseJDKVersion(*jdkFlag)
	if err != nil {
		return nil, err
	}

	profile, err := memory.ParseProfile(*profileFlag)
	if err != nil {
		return nil, err
	}

	gc, err := memory.ParseGCStrategy(*gcFlag)
	if err != nil {
		return nil, err
	}

	if *threadsFlag < 0 {
		return nil, fmt.Errorf("error in -threads flag: value must be >= 0")
	}
	if *classesFlag < 0 {
		return nil, fmt.Errorf("error in -loaded-classes flag: value must be >= 0")
	}
	if *loadFactorFlag <= 0 || *loadFactorFlag > 1.0 {
		return nil, fmt.Errorf("error in -class-load-factor flag: must be in (0.0, 1.0]")
	}
	if *headRoomFlag >= 100 {
		return nil, fmt.Errorf("error in -headroom flag: must be < 100, got %.2f", *headRoomFlag)
	}
	if *xmsRatioFlag < 0 || *xmsRatioFlag > 1.0 {
		return nil, fmt.Errorf("error in -xms-ratio flag: must be in [0.0, 1.0], got %.2f", *xmsRatioFlag)
	}
	if *compactHdrsFlag && jdk < memory.JDK25 {
		return nil, fmt.Errorf("-compact-headers requires -jdk=25 (JEP 519)")
	}

	// Resolve total memory (explicit flag or cgroup/host auto-detection)
	var (
		totMem    memory.MemSize
		memSource string
	)
	if *totalMemoryFlag != "" {
		totMem, err = memory.NewMemSizeFromString(*totalMemoryFlag)
		if err != nil {
			return nil, fmt.Errorf("error in -total-memory flag: %w", err)
		}
		if totMem.LessThan(memory.MemSize(memory.Kilo)) {
			return nil, fmt.Errorf("total memory (-total-memory flag) must be at least 1K")
		}
		memSource = "flag (-total-memory)"
	} else {
		if detector == nil {
			detector = memory.DefaultMemoryDetector()
		}
		totMem, memSource, err = detector.Detect()
		if err != nil {
			return nil, err
		}
	}

	// Scan app path if provided and -loaded-classes not explicitly overridden
	var classCount *memory.ClassCountResult
	if *appPathFlag != "" && *classesFlag == 0 {
		classCount, err = memory.CountAppClasses(*appPathFlag, *loadFactorFlag)
		if err != nil {
			return nil, fmt.Errorf("error in -app-path flag: %w", err)
		}
	}

	return &Options{
		Config: memory.Config{
			JDK:             jdk,
			Profile:         profile,
			GC:              gc,
			TotalMemory:     totMem,
			MemorySource:    memSource,
			HeadRoomPercent: *headRoomFlag,
			Threads:         *threadsFlag,
			LoadedClasses:   *classesFlag,
			ClassCount:      classCount,
			XmsRatio:        *xmsRatioFlag,
			CompactHeaders:  *compactHdrsFlag,
			EmitGCFlags:     *emitGCFlag,
		},
		VmOptions: *vmOptionsFlag,
		Explain:   *explainFlag,
	}, nil
}

func printHelp(fs *flag.FlagSet, out io.Writer) {
	if out == nil {
		out = os.Stderr
	}
	fmt.Fprintf(out, "\n%s (JDK 21 / JDK 25 & Spring Boot)\n\n", ExecutableName)
	fmt.Fprintln(out, "Calculates optimal containerized JVM memory flags for Spring Boot applications")
	fmt.Fprintln(out, "running on JDK 21 or JDK 25 LTS. Outputs calculated JVM flags to stdout.")
	fmt.Fprintln(out, "Any memory flag already present in -vm-options is preserved and omitted from output.")
	fmt.Fprintln(out, "")
	fmt.Fprintln(out, "Examples:")
	fmt.Fprintf(out, "  # Auto-detect container memory for Spring Boot MVC on JDK 21:\n")
	fmt.Fprintf(out, "  $ %s -explain\n\n", ExecutableName)
	fmt.Fprintf(out, "  # Spring Boot 3.2+ with Virtual Threads on 2Gi container:\n")
	fmt.Fprintf(out, "  $ %s -total-memory=2Gi -profile=virtual-threads -xms-ratio=1.0\n\n", ExecutableName)
	fmt.Fprintf(out, "  # Spring Boot WebFlux + Generational ZGC + Fat JAR scan on JDK 25 with Compact Object Headers:\n")
	fmt.Fprintf(out, "  $ %s -jdk=25 -total-memory=4Gi -profile=webflux -gc=zgc -compact-headers -app-path=app.jar -explain\n\n", ExecutableName)
	fmt.Fprintf(out, "Usage of %s:\n", ExecutableName)
	fs.PrintDefaults()
}
