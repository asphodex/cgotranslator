package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExamples(t *testing.T) {
	for _, from := range []string{"c", "go"} {
		to := map[string]string{"c": "go", "go": "c"}[from]
		root := filepath.Join("..", "..", "testdata", from+"2"+to)
		files, err := filepath.Glob(filepath.Join(root, "*", "input."+from))
		if err != nil || len(files) == 0 {
			t.Fatalf("fixtures: %v", err)
		}
		for _, file := range files {
			src, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			for _, target := range []string{from, to} {
				t.Run(filepath.Base(filepath.Dir(file))+"_"+from+"2"+target, func(t *testing.T) {
					r := analyze(request{Source: string(src), Name: filepath.Base(file), From: from, To: target})
					if len(r.Errors) > 0 || r.Code == "" || len(r.Tokens) == 0 || r.ASTDump == "" || r.IRDump == "" || r.Log == "" {
						t.Fatalf("incomplete result: %v", r.Errors)
					}
					for kind, nodes := range map[string][]node{"File": r.AST, "Program": r.IR} {
						if len(nodes) < 2 || nodes[0].Kind != kind || nodes[0].Parent != -1 {
							t.Fatalf("missing root %s", kind)
						}
						for i, n := range nodes[1:] {
							if n.Parent < 0 || n.Parent > i || n.Role == "" {
								t.Fatalf("bad edge: %+v", n)
							}
						}
					}
					if target == from {
						return
					}
					want, err := os.ReadFile(filepath.Join(filepath.Dir(file), "expected."+target))
					if err != nil {
						t.Fatal(err)
					}
					if r.Code != strings.ReplaceAll(string(want), "\r\n", "\n") {
						t.Fatalf("unexpected output:\n%s", r.Code)
					}
				})
			}
		}
	}
}

func TestSemanticToggle(t *testing.T) {
	in := request{Name: "пример.go", From: "go", To: "c", Source: "package main\nfunc square(n int) int { return n*x }"}
	r := analyze(in)
	if len(r.Errors) != 1 || r.Errors[0].Phase != "sem" || r.Errors[0].Pos.Line != 2 || r.Code != "" || len(r.AST) == 0 || len(r.IR) == 0 {
		t.Fatalf("semantic diagnostics: %v", r.Errors)
	}
	in.NoSem = true
	if r = analyze(in); len(r.Errors) > 0 || r.Code == "" {
		t.Fatal("skipping semantics failed")
	}
}

func TestIncompleteInput(t *testing.T) {
	for _, tc := range []struct{ from, src string }{
		{"c", "}"}, {"c", "union X { int x; }; "}, {"c", "struct S { + };"}, {"c", "int main("},
		{"go", "package main\n}"}, {"go", "package main\nimport ( }"}, {"go", "package main\nreturn 1"},
	} {
		r := analyze(request{From: tc.from, To: "c", Source: tc.src})
		if len(r.Errors) == 0 || len(r.Tokens) == 0 || r.Code != "" {
			t.Errorf("missing diagnostics: %q", tc.src)
		}
	}
}

func TestLocalInterface(t *testing.T) {
	app := studio{host: "127.0.0.1:1024"}
	handler := app.handler()
	for _, tc := range []struct {
		method, path, origin string
		want                 int
	}{
		{"GET", "/", "", http.StatusOK},
		{"GET", "/app.js", "", 200},
		{"POST", "/translate", "https://example.org", 403},
		{"POST", "/translate", "", 400},
	} {
		req := httptest.NewRequest(tc.method, "http://"+app.host+tc.path, strings.NewReader("{}"))
		req.Header.Set("Origin", tc.origin)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s %s got %d", tc.method, tc.path, rec.Code)
		}
	}
}
