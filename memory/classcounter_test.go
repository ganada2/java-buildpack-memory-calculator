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
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/ganada2/java-buildpack-memory-calculator/memory"
)

func buildZipBytes(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCountAppClasses_SpringBootFatJar(t *testing.T) {
	dir := t.TempDir()

	// Create a nested dependency JAR with 10 classes + 1 module-info.class (ignored)
	depJar := buildZipBytes(t, map[string][]byte{
		"org/example/Dep1.class":  []byte("cafebabe"),
		"org/example/Dep2.class":  []byte("cafebabe"),
		"org/example/Dep3.class":  []byte("cafebabe"),
		"org/example/Dep4.class":  []byte("cafebabe"),
		"org/example/Dep5.class":  []byte("cafebabe"),
		"org/example/Dep6.class":  []byte("cafebabe"),
		"org/example/Dep7.class":  []byte("cafebabe"),
		"org/example/Dep8.class":  []byte("cafebabe"),
		"org/example/Dep9.class":  []byte("cafebabe"),
		"org/example/Dep10.class": []byte("cafebabe"),
		"module-info.class":       []byte("cafebabe"),
	})

	// Create a Spring Boot Fat JAR with 10 app classes + BOOT-INF/lib/dep.jar
	fatJarBytes := buildZipBytes(t, map[string][]byte{
		"BOOT-INF/classes/com/app/App.class":          []byte("cafebabe"),
		"BOOT-INF/classes/com/app/Controller.class":   []byte("cafebabe"),
		"BOOT-INF/classes/com/app/Service.class":      []byte("cafebabe"),
		"BOOT-INF/classes/com/app/Repository.class":   []byte("cafebabe"),
		"BOOT-INF/classes/com/app/Entity.class":       []byte("cafebabe"),
		"BOOT-INF/classes/com/app/Dto.class":          []byte("cafebabe"),
		"BOOT-INF/classes/com/app/Config.class":       []byte("cafebabe"),
		"BOOT-INF/classes/com/app/Filter.class":       []byte("cafebabe"),
		"BOOT-INF/classes/com/app/Mapper.class":       []byte("cafebabe"),
		"BOOT-INF/classes/com/app/Util.class":         []byte("cafebabe"),
		"BOOT-INF/classes/com/app/package-info.class": []byte("cafebabe"),
		"BOOT-INF/lib/dep.jar":                        depJar,
	})

	jarPath := filepath.Join(dir, "app.jar")
	if err := os.WriteFile(jarPath, fatJarBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := memory.CountAppClasses(jarPath, 0.5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.TotalClassFiles != 20 {
		t.Errorf("TotalClassFiles = %d, want 20", res.TotalClassFiles)
	}
	if res.NestedJarCount != 1 {
		t.Errorf("NestedJarCount = %d, want 1", res.NestedJarCount)
	}
	wantEstimated := 10 + memory.BaseJDKRuntimeClasses
	if res.EstimatedLoaded != wantEstimated {
		t.Errorf("EstimatedLoaded = %d, want %d", res.EstimatedLoaded, wantEstimated)
	}
}

func TestCountAppClasses_UnpackedDirectory(t *testing.T) {
	dir := t.TempDir()
	classesDir := filepath.Join(dir, "BOOT-INF", "classes", "com", "app")
	libDir := filepath.Join(dir, "BOOT-INF", "lib")
	if err := os.MkdirAll(classesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(classesDir, "App.class"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(classesDir, "Service.class"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	depJar := buildZipBytes(t, map[string][]byte{
		"a/B.class": []byte("x"),
		"a/C.class": []byte("x"),
	})
	if err := os.WriteFile(filepath.Join(libDir, "dep.jar"), depJar, 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := memory.CountAppClasses(dir, 0.5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.TotalClassFiles != 4 {
		t.Errorf("TotalClassFiles = %d, want 4", res.TotalClassFiles)
	}
	if res.NestedJarCount != 1 {
		t.Errorf("NestedJarCount = %d, want 1", res.NestedJarCount)
	}
	if res.EstimatedLoaded != 2+memory.BaseJDKRuntimeClasses {
		t.Errorf("EstimatedLoaded = %d, want %d", res.EstimatedLoaded, 2+memory.BaseJDKRuntimeClasses)
	}
}
