// Command eventmap-upcast patches eventmap-gen output so historical event versions upcast
// to the latest schema during decode.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"unicode"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "eventmap-upcast: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	file := flag.String("file", "eventmap_gen.go", "generated mapping file")
	testFile := flag.String("test-file", "eventmap_gen_test.go", "generated mapping test file")
	event := flag.String("event", "", "event struct name")
	fromVersion := flag.Int("from", 1, "source event version")
	toVersion := flag.Int("to", 2, "target event version")
	patchTests := flag.Bool("patch-tests", false, "update generated tests that assume the source version is decoded")
	flag.Parse()

	if *event == "" {
		return fmt.Errorf("-event is required")
	}
	if *fromVersion < 1 || *toVersion <= *fromVersion {
		return fmt.Errorf("invalid version range %d -> %d", *fromVersion, *toVersion)
	}

	source, err := os.ReadFile(*file)
	if err != nil {
		return fmt.Errorf("read %s: %w", *file, err)
	}
	patched, err := patchMapping(string(source), *event, *fromVersion, *toVersion)
	if err != nil {
		return err
	}
	if err := os.WriteFile(*file, []byte(patched), 0o600); err != nil {
		return fmt.Errorf("write %s: %w", *file, err)
	}

	if *patchTests {
		testSource, readErr := os.ReadFile(*testFile)
		if readErr != nil {
			return fmt.Errorf("read %s: %w", *testFile, readErr)
		}
		patchedTests := patchGeneratedTests(string(testSource), *fromVersion, *toVersion)
		if err := os.WriteFile(*testFile, []byte(patchedTests), 0o600); err != nil {
			return fmt.Errorf("write %s: %w", *testFile, err)
		}
	}
	return nil
}

func patchMapping(source, event string, fromVersion, toVersion int) (string, error) {
	fromAlias, err := detectVersionAlias(source, fromVersion)
	if err != nil {
		return "", err
	}
	toAlias, err := detectVersionAlias(source, toVersion)
	if err != nil {
		return "", err
	}

	oldReturn := "\t\t\treturn e, nil\n"
	upcastReturn := fmt.Sprintf("\t\t\treturn %s.Upcast(e), nil\n", toAlias)
	blockHeader := fmt.Sprintf("\tcase %q:\n\t\tswitch pe.EventVersion {\n\t\tcase %d:\n\t\t\tvar e %s.%s\n",
		event, fromVersion, fromAlias, event)
	start := strings.Index(source, blockHeader)
	if start < 0 {
		return "", fmt.Errorf("could not find decode block for %s v%d", event, fromVersion)
	}
	blockEnd := strings.Index(source[start+len(blockHeader):], "\t\tcase ")
	searchRegionEnd := len(source)
	if blockEnd >= 0 {
		searchRegionEnd = start + len(blockHeader) + blockEnd
	}
	region := source[start:searchRegionEnd]
	if strings.Contains(region, upcastReturn) {
		return source, nil
	}
	returnIndex := strings.Index(region, oldReturn)
	if returnIndex < 0 {
		return "", fmt.Errorf("could not find return block for %s v%d", event, fromVersion)
	}
	absolute := start + returnIndex
	patched := source[:absolute] + upcastReturn + source[absolute+len(oldReturn):]
	return patched, nil
}

func detectVersionAlias(source string, version int) (string, error) {
	wantSuffix := fmt.Sprintf("/domain/events/v%d", version)
	lines := strings.Split(source, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !strings.Contains(trimmed, wantSuffix+"\"") {
			continue
		}
		fields := strings.Fields(trimmed)
		switch len(fields) {
		case 1:
			return fmt.Sprintf("v%d", version), nil
		case 2:
			return fields[0], nil
		}
	}
	return "", fmt.Errorf("could not find import alias for %s", wantSuffix)
}

func patchGeneratedTests(source string, fromVersion, toVersion int) string {
	fromAlias, fromErr := detectVersionAlias(source, fromVersion)
	toAlias, toErr := detectVersionAlias(source, toVersion)
	if fromErr != nil || toErr != nil {
		return source
	}
	replacements := []struct {
		old string
		new string
	}{
		{
			old: fmt.Sprintf("FromESEventAs[%s.", fromAlias),
			new: fmt.Sprintf("FromESEventAs[%s.", toAlias),
		},
		{
			old: fmt.Sprintf("domainEvents[0].(%s.", fromAlias),
			new: fmt.Sprintf("domainEvents[0].(%s.", toAlias),
		},
		{
			old: fmt.Sprintf("Expected %%T, got %%T\", %s.", fromAlias),
			new: fmt.Sprintf("Expected %%T, got %%T\", %s.", toAlias),
		},
		{
			old: fmt.Sprintf("anyEvent.(%s.", fromAlias),
			new: fmt.Sprintf("anyEvent.(%s.", toAlias),
		},
	}
	for _, replacement := range replacements {
		source = replaceTypeReference(source, replacement.old, replacement.new)
	}
	return source
}

func replaceTypeReference(source, oldPrefix, newPrefix string) string {
	var out strings.Builder
	for i := 0; i < len(source); {
		if strings.HasPrefix(source[i:], oldPrefix) {
			out.WriteString(newPrefix)
			i += len(oldPrefix)
			start := i
			for i < len(source) && (unicode.IsLetter(rune(source[i])) || unicode.IsDigit(rune(source[i])) || source[i] == '_') {
				i++
			}
			out.WriteString(source[start:i])
			continue
		}
		out.WriteByte(source[i])
		i++
	}
	return out.String()
}
