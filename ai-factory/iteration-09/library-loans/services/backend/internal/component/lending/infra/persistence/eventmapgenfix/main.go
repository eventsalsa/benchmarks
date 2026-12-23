package main

import (
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var eventIDNewPattern = regexp.MustCompile(`EventID:\s+uuid\.New\(\)`)

func main() {
	output := flag.String("output", ".", "directory containing generated event mapping files")
	filename := flag.String("filename", "event_mapping.gen.go", "generated event mapping filename")
	flag.Parse()

	basePath := filepath.Join(*output, *filename)
	testPath := filepath.Join(*output, strings.TrimSuffix(*filename, ".go")+"_test.go")
	for _, path := range []string{basePath, testPath} {
		if err := fixFile(path); err != nil {
			fmt.Fprintf(os.Stderr, "eventmapgenfix: %v\n", err)
			os.Exit(1)
		}
	}
}

func fixFile(path string) error {
	// #nosec G304 -- path is derived from the generator's fixed output directory and filename flags.
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	text := string(data)
	if !strings.Contains(text, `"github.com/google/uuid"`) {
		if !strings.Contains(text, "\t\"uuid\"\n") {
			return fmt.Errorf("%s: expected generated standard uuid import", path)
		}
		text = strings.Replace(text, "\t\"uuid\"\n", "", 1)
		marker := "\t\"eventsalsa.dev/store\"\n"
		if !strings.Contains(text, marker) {
			return fmt.Errorf("%s: missing store import marker", path)
		}
		text = strings.Replace(text, marker, "\t\"github.com/google/uuid\"\n"+marker, 1)
	}
	text = strings.ReplaceAll(text, "uuid.Nil()", "[16]byte(uuid.Nil)")
	text = eventIDNewPattern.ReplaceAllString(text, "EventID: [16]byte(uuid.New())")
	formatted, err := format.Source([]byte(text))
	if err != nil {
		return fmt.Errorf("format %s: %w", path, err)
	}
	// #nosec G304 G306 G703 -- path is derived from the generator's fixed output flags and files use private permissions.
	if err := os.WriteFile(path, formatted, 0o600); err != nil {
		return err
	}
	return nil
}
