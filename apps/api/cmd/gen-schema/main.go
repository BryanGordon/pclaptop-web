// Command gen-schema writes the committed JSON Schema documents from the
// catalog structs.
//
// Run it from apps/api (the root `pnpm gen` script does that for you):
//
//	go run ./cmd/gen-schema
//	go run ./cmd/gen-schema -check
//
// The -check form regenerates in memory and fails when the committed files are
// stale, which is the guard that keeps the schema from drifting without CI.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"pclaptop/api/internal/schemagen"
)

// outDir is relative to apps/api, the working directory the root script uses.
const outDir = "internal/catalogschema"

func main() {
	check := flag.Bool("check", false, "verify the committed schemas are up to date instead of writing them")
	flag.Parse()

	files, err := schemagen.Generate()
	if err != nil {
		fail("generating schemas", err)
	}

	if *check {
		if err := verify(files); err != nil {
			fail("checking schemas", err)
		}
		fmt.Println("schemas are up to date")
		return
	}

	for _, name := range sortedNames(files) {
		path := filepath.Join(outDir, name)
		if err := os.WriteFile(path, files[name], 0o644); err != nil {
			fail("writing "+path, err)
		}
		fmt.Println("wrote", path)
	}
}

func verify(files map[string][]byte) error {
	var stale []string
	for _, name := range sortedNames(files) {
		path := filepath.Join(outDir, name)
		committed, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("reading %s: %w (run pnpm gen from the repository root)", path, err)
		}
		if !bytes.Equal(normalize(committed), normalize(files[name])) {
			stale = append(stale, path)
		}
	}
	if len(stale) > 0 {
		return fmt.Errorf("out of date: %v (run pnpm gen from the repository root)", stale)
	}
	return nil
}

// normalize ignores the line-ending difference Git may introduce on Windows.
func normalize(data []byte) []byte {
	return bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
}

func sortedNames(files map[string][]byte) []string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func fail(action string, err error) {
	fmt.Fprintf(os.Stderr, "%s: %v\n", action, err)
	os.Exit(1)
}
