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

package integration_test

import (
	"archive/zip"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var binPath string

func TestMain(m *testing.M) {
	tmpDir, err := os.MkdirTemp("", "jbmc-integration-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmpDir)

	binPath = filepath.Join(tmpDir, "java-buildpack-memory-calculator")
	cmd := exec.Command("go", "build", "-o", binPath, "..")
	if out, err := cmd.CombinedOutput(); err != nil {
		panic("failed to build binary: " + err.Error() + "\n" + string(out))
	}

	os.Exit(m.Run())
}

func runCLI(args ...string) (string, string, error) {
	cmd := exec.Command(binPath, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func TestCLI_Help(t *testing.T) {
	stdout, stderr, err := runCLI("-help")
	if err != nil {
		t.Fatalf("expected exit 0 for -help, got %v (stderr: %s)", err, stderr)
	}
	if stdout != "" {
		t.Errorf("expected empty stdout on -help, got %q", stdout)
	}
	if !strings.Contains(stderr, "JDK 21 / JDK 25 & Spring Boot") {
		t.Errorf("help text missing header, got:\n%s", stderr)
	}
}

func TestCLI_JDK21_VirtualThreads_WithExplain(t *testing.T) {
	stdout, stderr, err := runCLI(
		"-total-memory=2Gi",
		"-profile=virtual-threads",
		"-xms-ratio=1.0",
		"-explain",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v\nstderr: %s", err, stderr)
	}
	for _, flag := range []string{"-Xms", "-Xmx", "-Xss1M", "-XX:ReservedCodeCacheSize=240M", "-XX:MaxDirectMemorySize=64M", "-XX:MaxMetaspaceSize=", "-XX:+UseG1GC"} {
		if !strings.Contains(stdout, flag) {
			t.Errorf("stdout %q missing %q", stdout, flag)
		}
	}
	if !strings.Contains(stderr, "JVM Memory Calculation Report (JDK 21 | Spring Boot: virtual-threads)") {
		t.Errorf("stderr missing explain header:\n%s", stderr)
	}
}

func TestCLI_JDK25_ZGC_CompactHeaders_AndFatJar(t *testing.T) {
	dir := t.TempDir()
	jarPath := filepath.Join(dir, "demo-app.jar")

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range []string{
		"BOOT-INF/classes/com/demo/App.class",
		"BOOT-INF/classes/com/demo/Controller.class",
		"BOOT-INF/classes/com/demo/Service.class",
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte("cafebabe"))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(jarPath, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, err := runCLI(
		"-jdk=25",
		"-total-memory=4Gi",
		"-profile=webflux",
		"-gc=zgc",
		"-compact-headers",
		"-app-path="+jarPath,
		"-explain",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v\nstderr: %s", err, stderr)
	}
	if !strings.Contains(stdout, "-XX:+UseZGC") {
		t.Errorf("stdout %q missing -XX:+UseZGC", stdout)
	}
	if strings.Contains(stdout, "-XX:+ZGenerational") {
		t.Errorf("stdout %q should not include -XX:+ZGenerational on JDK 25", stdout)
	}
	if !strings.Contains(stdout, "-XX:+UseCompactObjectHeaders") {
		t.Errorf("stdout %q missing -XX:+UseCompactObjectHeaders", stdout)
	}
	if !strings.Contains(stdout, "-XX:MaxDirectMemorySize=256M") {
		t.Errorf("stdout %q missing 256M direct memory for 4Gi WebFlux", stdout)
	}
	if !strings.Contains(stderr, "scanned "+jarPath) {
		t.Errorf("stderr missing scanned jar info:\n%s", stderr)
	}
}

func TestCLI_InvalidFlags(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		errText string
	}{
		{"unsupported jdk", []string{"-jdk=17", "-total-memory=1G"}, "unsupported JDK version 17"},
		{"invalid profile", []string{"-profile=struts", "-total-memory=1G"}, "invalid profile"},
		{"invalid gc", []string{"-gc=cms", "-total-memory=1G"}, "invalid GC strategy"},
		{"compact headers on jdk21", []string{"-jdk=21", "-compact-headers", "-total-memory=1G"}, "-compact-headers requires -jdk=25"},
		{"insufficient memory", []string{"-total-memory=64M", "-profile=mvc"}, "insufficient memory remaining for heap"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, err := runCLI(tc.args...)
			if err == nil {
				t.Fatalf("expected error for %s, got nil (stdout: %q)", tc.name, stdout)
			}
			if stdout != "" {
				t.Errorf("expected empty stdout on error, got %q", stdout)
			}
			if !strings.Contains(stderr, tc.errText) {
				t.Errorf("stderr %q does not contain %q", stderr, tc.errText)
			}
		})
	}
}
