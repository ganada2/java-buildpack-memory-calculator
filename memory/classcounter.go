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
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	// DefaultClassLoadFactor is the fraction of classpath .class files typically loaded at runtime
	// by a Spring Boot application (matching Paketo Buildpacks libjvm empirical heuristics).
	DefaultClassLoadFactor = 0.35

	// BaseJDKRuntimeClasses approximates the JDK 21/25 + Spring Boot bootstrap runtime classes
	// loaded from the JDK modules (jrt:/), which are not present in application JARs.
	BaseJDKRuntimeClasses = 4500
)

// ClassCountResult summarizes the result of scanning an application JAR or directory.
type ClassCountResult struct {
	Path               string
	TotalClassFiles    int
	NestedJarCount     int
	LoadFactor         float64
	BaseJDKClasses     int
	EstimatedLoaded    int
}

// CountAppClasses scans a Spring Boot Fat JAR, regular JAR/WAR, or unpacked application directory
// and estimates the number of loaded classes at runtime.
func CountAppClasses(appPath string, loadFactor float64) (*ClassCountResult, error) {
	if loadFactor <= 0 || loadFactor > 1.0 {
		loadFactor = DefaultClassLoadFactor
	}

	info, err := os.Stat(appPath)
	if err != nil {
		return nil, fmt.Errorf("cannot access app path '%s': %w", appPath, err)
	}

	res := &ClassCountResult{
		Path:           appPath,
		LoadFactor:     loadFactor,
		BaseJDKClasses: BaseJDKRuntimeClasses,
	}

	if info.IsDir() {
		if err := scanDirectory(appPath, res); err != nil {
			return nil, err
		}
	} else {
		if err := scanJarFile(appPath, res); err != nil {
			return nil, err
		}
	}

	res.EstimatedLoaded = int(float64(res.TotalClassFiles)*loadFactor) + res.BaseJDKClasses
	return res, nil
}

func scanDirectory(root string, res *ClassCountResult) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		lower := strings.ToLower(d.Name())
		switch {
		case strings.HasSuffix(lower, ".class"):
			if !isModuleOrPackageInfo(d.Name()) {
				res.TotalClassFiles++
			}
		case strings.HasSuffix(lower, ".jar") || strings.HasSuffix(lower, ".war"):
			res.NestedJarCount++
			if err := scanJarFile(path, res); err != nil {
				return err
			}
		}
		return nil
	})
}

func scanJarFile(jarPath string, res *ClassCountResult) error {
	r, err := zip.OpenReader(jarPath)
	if err != nil {
		return fmt.Errorf("failed to open archive '%s': %w", jarPath, err)
	}
	defer r.Close()

	return scanZipReader(&r.Reader, res, true)
}

func scanZipReader(zr *zip.Reader, res *ClassCountResult, allowNested bool) error {
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := f.Name
		lower := strings.ToLower(name)

		if strings.HasSuffix(lower, ".class") {
			if !isModuleOrPackageInfo(filepath.Base(name)) {
				res.TotalClassFiles++
			}
			continue
		}

		// Spring Boot executable JARs embed dependencies in BOOT-INF/lib/*.jar (or WEB-INF/lib/*.jar)
		if allowNested && strings.HasSuffix(lower, ".jar") {
			res.NestedJarCount++
			if err := scanNestedJar(f, res); err != nil {
				return err
			}
		}
	}
	return nil
}

func scanNestedJar(f *zip.File, res *ClassCountResult) error {
	rc, err := f.Open()
	if err != nil {
		return fmt.Errorf("failed to open nested jar '%s': %w", f.Name, err)
	}
	defer rc.Close()

	data, err := io.ReadAll(rc)
	if err != nil {
		return fmt.Errorf("failed to read nested jar '%s': %w", f.Name, err)
	}

	nestedReader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("failed to parse nested jar '%s': %w", f.Name, err)
	}

	return scanZipReader(nestedReader, res, false)
}

func isModuleOrPackageInfo(baseName string) bool {
	return baseName == "module-info.class" || baseName == "package-info.class"
}
