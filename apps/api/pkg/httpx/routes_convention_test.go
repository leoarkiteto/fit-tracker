package httpx_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const profileRoutePrefix = "/api/profiles/"

// checkProfileRoutes parses one handler.go source and returns how many
// /api/profiles/ routes it registers plus a message for each violation of the
// convention: the first segment after /api/profiles/ is {profileId} and the
// handler is wrapped in httpx.RequireAuth.
func checkProfileRoutes(filename string, src any) (routes int, problems []string, err error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		return 0, nil, err
	}

	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) < 2 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "HandleFunc" {
			return true
		}
		lit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		pattern, uerr := strconv.Unquote(lit.Value)
		if uerr != nil {
			return true
		}

		path := pattern
		if i := strings.IndexByte(path, ' '); i >= 0 {
			path = strings.TrimLeft(path[i+1:], " ")
		}
		if !strings.HasPrefix(path, profileRoutePrefix) {
			return true
		}

		routes++
		pos := fset.Position(lit.Pos())
		where := fmt.Sprintf("%s:%d: route %q", pos.Filename, pos.Line, pattern)

		first, _, _ := strings.Cut(strings.TrimPrefix(path, profileRoutePrefix), "/")
		if first != "{profileId}" {
			problems = append(problems, where+": first segment after /api/profiles/ must be {profileId}, got "+strconv.Quote(first))
		}
		if !callsRequireAuth(call.Args[1]) {
			problems = append(problems, where+": handler must be wrapped in httpx.RequireAuth")
		}
		return true
	})

	return routes, problems, nil
}

// callsRequireAuth reports whether expr contains a call to httpx.RequireAuth,
// at any nesting depth (e.g. httpx.LimitBody(httpx.RequireAuth(...))).
func callsRequireAuth(expr ast.Expr) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "RequireAuth" {
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "httpx" {
				found = true
			}
		}
		return !found
	})
	return found
}

func TestProfileRoutesConvention(t *testing.T) {
	files, err := filepath.Glob("../../internal/*/handler/handler.go")
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("no handler.go files found; the glob is stale")
	}

	total := 0
	for _, f := range files {
		routes, problems, err := checkProfileRoutes(f, nil)
		if err != nil {
			t.Fatalf("parse %s: %v", f, err)
		}
		total += routes
		for _, p := range problems {
			t.Error(p)
		}
	}
	if total == 0 {
		t.Fatal("found no /api/profiles/ routes; the scan is broken")
	}
}

func TestCheckProfileRoutes(t *testing.T) {
	wrap := func(route string) string {
		return "package h\nfunc Router() {\n" + route + "\n}\n"
	}

	cases := []struct {
		name       string
		src        string
		wantRoutes int
		wantProbs  int
	}{
		{"guarded", wrap(`mux.HandleFunc("GET /api/profiles/{profileId}/x", httpx.RequireAuth(signer, H(svc)))`), 1, 0},
		{"guarded with limit body", wrap(`mux.HandleFunc("POST /api/profiles/{profileId}/x", httpx.LimitBody(httpx.RequireAuth(signer, H(svc))))`), 1, 0},
		{"misnamed wildcard", wrap(`mux.HandleFunc("GET /api/profiles/{pid}/x", httpx.RequireAuth(signer, H(svc)))`), 1, 1},
		{"literal segment", wrap(`mux.HandleFunc("GET /api/profiles/me/x", httpx.RequireAuth(signer, H(svc)))`), 1, 1},
		{"unguarded", wrap(`mux.HandleFunc("GET /api/profiles/{profileId}/x", H(svc))`), 1, 1},
		{"limit body only", wrap(`mux.HandleFunc("GET /api/profiles/{profileId}/x", httpx.LimitBody(H(svc)))`), 1, 1},
		{"misnamed and unguarded", wrap(`mux.HandleFunc("GET /api/profiles/{pid}/x", H(svc))`), 1, 2},
		{"route outside profiles", wrap(`mux.HandleFunc("GET /api/auth/me", H(svc))`), 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			routes, problems, err := checkProfileRoutes("fixture.go", c.src)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if routes != c.wantRoutes || len(problems) != c.wantProbs {
				t.Fatalf("routes=%d problems=%d (%v), want routes=%d problems=%d",
					routes, len(problems), problems, c.wantRoutes, c.wantProbs)
			}
			for _, p := range problems {
				if !strings.HasPrefix(p, "fixture.go:3: route ") {
					t.Errorf("problem %q does not name file:line and pattern", p)
				}
			}
		})
	}
}
