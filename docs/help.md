# Java Buildpack Memory Calculator Help
```

java-buildpack-memory-calculator (JDK 21 / JDK 25 & Spring Boot)

Calculates optimal containerized JVM memory flags for Spring Boot applications
running on JDK 21 or JDK 25 LTS. Outputs calculated JVM flags to stdout.
Any memory flag already present in -vm-options is preserved and omitted from output.

Examples:
  # Auto-detect container memory for Spring Boot MVC on JDK 21:
  $ java-buildpack-memory-calculator -explain

  # Spring Boot 3.2+ with Virtual Threads on 2Gi container:
  $ java-buildpack-memory-calculator -total-memory=2Gi -profile=virtual-threads -xms-ratio=1.0

  # Spring Boot WebFlux + Generational ZGC + Fat JAR scan on JDK 25 with Compact Object Headers:
  $ java-buildpack-memory-calculator -jdk=25 -total-memory=4Gi -profile=webflux -gc=zgc -compact-headers -app-path=app.jar -explain

Usage of java-buildpack-memory-calculator:
  -app-path string
    	path to a Spring Boot Fat JAR/WAR, JAR, or unpacked directory to estimate loaded classes
  -class-load-factor float
    	fraction of classpath .class files expected to load when using -app-path (0.0-1.0] (default 0.35)
  -compact-headers
    	enable -XX:+UseCompactObjectHeaders (JDK 25 JEP 519)
  -emit-gc
    	emit the selected GC flag(s) if no GC flag is present in -vm-options (default true)
  -explain
    	print a detailed memory breakdown report to stderr
  -gc string
    	GC strategy: 'auto', 'g1', 'zgc', 'serial', or 'parallel' (default "auto")
  -headroom float
    	percentage of total memory reserved for JVM/GC/OS native overhead (< 0 = GC-based default) (default -1)
  -help
    	print description, flags, and usage examples
  -jdk int
    	target JDK LTS version: 21 or 25 (default 21)
  -loaded-classes int
    	estimated number of loaded classes (0 = scan -app-path or use profile default)
  -profile string
    	Spring Boot workload profile: 'mvc', 'virtual-threads', 'webflux', or 'batch' (default "mvc")
  -threads int
    	number of platform threads (0 = use profile default)
  -total-memory string
    	total memory available (e.g. '1G', '512Mi', '2Gi'); auto-detected from cgroup/host if omitted
  -vm-options string
    	user-supplied JVM options (e.g. JAVA_OPTS / JAVA_TOOL_OPTIONS)
  -xms-ratio float
    	ratio of -Xmx to set as -Xms (e.g. 1.0 sets -Xms=-Xmx, 0 disables -Xms)
```
