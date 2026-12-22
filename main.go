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

package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/ganada2/java-buildpack-memory-calculator/flags"
	"github.com/ganada2/java-buildpack-memory-calculator/memory"
)

func main() {
	opts, err := flags.Parse(os.Args[1:], memory.DefaultMemoryDetector(), os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintf(os.Stderr, "%s\n", err)
		os.Exit(1)
	}
	if opts.ShowHelp {
		os.Exit(0)
	}

	vmOptions, err := memory.NewVmOptions(opts.VmOptions)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Problem with -vm-options: %s\n", err)
		os.Exit(1)
	}

	allocator := memory.NewAllocator(vmOptions)
	if err := allocator.Calculate(opts.Config); err != nil {
		fmt.Fprintf(os.Stderr, "Cannot calculate JVM memory configuration: %s\n", err)
		os.Exit(1)
	}

	if opts.Explain {
		fmt.Fprint(os.Stderr, allocator.Breakdown().FormatExplain())
	}

	// Print calculated JVM switches to stdout for direct consumption by JAVA_OPTS / JAVA_TOOL_OPTIONS
	fmt.Fprint(os.Stdout, allocator.String())
}
