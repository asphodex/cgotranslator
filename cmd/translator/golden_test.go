package main

// Golden / integration tests. Each subdirectory under testdata/{go2c,c2go}
// holds one example:
//
//   testdata/
//     go2c/<name>/{input.go,  expected.c}
//     c2go/<name>/{input.c,   expected.go}
//
// The test walks the tree, runs the full pipeline (parse → translate → sem
// → codegen), and compares the generated output to the expected.* file. A
// missing expected.* skips the comparison — useful when you're working on a
// new example and want to keep it parsing without yet pinning its output.

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"cgotranslator/internal/codegen/cgen"
	"cgotranslator/internal/codegen/gogen"
	"cgotranslator/internal/ir"
	"cgotranslator/internal/parser/cparser"
	"cgotranslator/internal/parser/goparser"
	"cgotranslator/internal/semantic"
	"cgotranslator/internal/translate/ctoir"
	"cgotranslator/internal/translate/gotoir"
)

func TestGoldenGo2C(t *testing.T) {
	runGolden(t, "go2c", "input.go", "expected.c", goToC)
}

func TestGoldenC2Go(t *testing.T) {
	runGolden(t, "c2go", "input.c", "expected.go", cToGo)
}

func TestGoldenC2CRoundTrip(t *testing.T) {
	// Round-trip C through IR back to C. No expected file; we just assert the
	// pipeline produces *some* output without errors. Catches translator
	// regressions even when we haven't committed a golden.
	runGolden(t, "c2go", "input.c", "", cToC)
}

func TestGoldenGo2GoRoundTrip(t *testing.T) {
	runGolden(t, "go2c", "input.go", "", goToGo)
}

func runGolden(t *testing.T, subdir, inputName, expectedName string, pipeline func([]byte, string) ([]byte, error)) {
	t.Helper()
	root := filepath.Join("..", "..", "testdata", subdir)
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("listing %s: %v", root, err)
	}
	if len(entries) == 0 {
		t.Fatalf("no examples under %s", root)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(root, name)
			src, err := os.ReadFile(filepath.Join(dir, inputName))
			if err != nil {
				t.Fatalf("read input: %v", err)
			}
			got, err := pipeline(src, inputName)
			if err != nil {
				t.Fatalf("pipeline: %v", err)
			}
			if expectedName == "" {
				return // no comparison wanted; just running for crash-coverage
			}
			expected, err := os.ReadFile(filepath.Join(dir, expectedName))
			if err != nil {
				if os.IsNotExist(err) {
					t.Skip("no expected file; skipping comparison")
				}
				t.Fatalf("read expected: %v", err)
			}
			if !bytes.Equal(normalize(got), normalize(expected)) {
				t.Fatalf("output differs.\n--- got ---\n%s\n--- want ---\n%s", got, expected)
			}
		})
	}
}

// normalize strips CRLF so the test passes on Windows checkouts that may have
// converted line endings during git pull.
func normalize(b []byte) []byte {
	return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
}

func goToC(src []byte, name string) ([]byte, error) {
	prog, err := parseGoToIR(src, name)
	if err != nil {
		return nil, err
	}
	if err := semantic.Analyze(prog); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := cgen.Generate(&b, prog); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func goToGo(src []byte, name string) ([]byte, error) {
	prog, err := parseGoToIR(src, name)
	if err != nil {
		return nil, err
	}
	if err := semantic.Analyze(prog); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := gogen.Generate(&b, prog); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func cToC(src []byte, name string) ([]byte, error) {
	prog, err := parseCToIR(src, name)
	if err != nil {
		return nil, err
	}
	if err := semantic.Analyze(prog); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := cgen.Generate(&b, prog); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func cToGo(src []byte, name string) ([]byte, error) {
	prog, err := parseCToIR(src, name)
	if err != nil {
		return nil, err
	}
	if err := semantic.Analyze(prog); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := gogen.Generate(&b, prog); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func parseGoToIR(src []byte, name string) (*ir.Program, error) {
	file, err := goparser.NewFromBytes(src, name).ParseFile()
	if err != nil {
		return nil, err
	}
	return gotoir.Translate(file)
}

func parseCToIR(src []byte, name string) (*ir.Program, error) {
	file, err := cparser.NewFromBytes(src, name).ParseFile()
	if err != nil {
		return nil, err
	}
	return ctoir.Translate(file)
}
