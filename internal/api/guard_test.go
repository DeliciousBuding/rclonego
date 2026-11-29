package api

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"testing"
)

type registeredRoute struct {
	method string
	path   string
}

var routeParamPattern = regexp.MustCompile(`\{[^}]+\}`)

func parseRegisteredRoutes(t *testing.T) []registeredRoute {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "server.go", nil, 0)
	if err != nil {
		t.Fatalf("parse server.go: %v", err)
	}
	var routes []registeredRoute
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "HandleFunc" || len(call.Args) < 1 {
			return true
		}
		lit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		pattern := strings.Trim(lit.Value, `"`)
		method, routePath, ok := strings.Cut(pattern, " ")
		if !ok {
			t.Fatalf("registered route %q missing HTTP method prefix", pattern)
		}
		routes = append(routes, registeredRoute{method: method, path: routePath})
		return true
	})
	if len(routes) == 0 {
		t.Fatal("failed to extract any registered routes from server.go")
	}
	return routes
}

func instantiateRoutePath(template string) string {
	return routeParamPattern.ReplaceAllString(template, "sample")
}

// TestRegisteredRoutesMatchOpenAPIAndDelegatedGuards enforces two permanent
// in-package invariants whenever internal/api is edited:
//  1. Every route registered in Server.Handler() matches openapi.json 1:1 (both
//     directions, method + path).
//  2. Every registered GET route is explicitly classified in readEndpointAllowed
//     or the explicit read-token deny list (so a new GET route cannot silently
//     bypass review or break read-only observers), and no mutating route is ever
//     admitted by readEndpointAllowed.
func TestRegisteredRoutesMatchOpenAPIAndDelegatedGuards(t *testing.T) {
	routes := parseRegisteredRoutes(t)

	var doc struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(Contract(), &doc); err != nil {
		t.Fatalf("unmarshal embedded openapi.json: %v", err)
	}

	registered := map[string]bool{}
	for _, r := range routes {
		key := r.method + " " + r.path
		if registered[key] {
			t.Fatalf("duplicate registered route: %s", key)
		}
		registered[key] = true
	}

	documented := map[string]bool{}
	for p, methods := range doc.Paths {
		for m := range methods {
			documented[strings.ToUpper(m)+" "+p] = true
		}
	}

	var missingInOpenAPI, extraInOpenAPI []string
	for key := range registered {
		if !documented[key] {
			missingInOpenAPI = append(missingInOpenAPI, key)
		}
	}
	for key := range documented {
		if !registered[key] {
			extraInOpenAPI = append(extraInOpenAPI, key)
		}
	}
	sort.Strings(missingInOpenAPI)
	sort.Strings(extraInOpenAPI)
	if len(missingInOpenAPI) > 0 || len(extraInOpenAPI) > 0 {
		t.Fatalf("server.go and openapi.json drifted (run `python scripts/update_contract.py`):\n  missing in openapi.json: %v\n  extra in openapi.json:   %v",
			missingInOpenAPI, extraInOpenAPI)
	}

	// GET routes intentionally denied to read-scoped delegated tokens.
	// Adding a new owner-only GET route requires adding it here deliberately,
	// while read-observable GET routes belong in readEndpointAllowed.
	explicitlyOwnerOnlyGET := map[string]bool{
		"/api/v1/files/preview": true,
	}

	for _, r := range routes {
		concrete := instantiateRoutePath(r.path)
		allowedRead := readEndpointAllowed(r.method, concrete)
		if r.method != http.MethodGet {
			if allowedRead {
				t.Fatalf("mutating route %s %s was admitted by readEndpointAllowed", r.method, r.path)
			}
			continue
		}
		if explicitlyOwnerOnlyGET[r.path] {
			if allowedRead {
				t.Fatalf("owner-only GET route %s must stay denied in readEndpointAllowed", r.path)
			}
			continue
		}
		if !allowedRead {
			t.Fatalf("GET route %s is neither in readEndpointAllowed nor explicitly marked owner-only in guard_test.go", r.path)
		}
	}

	// Verify taskEndpointAllowed never admits DELETE/PUT or owner-only administration routes.
	forbiddenTaskPrefixes := []string{
		"/api/v1/tokens", "/api/v1/accounts", "/api/v1/engine",
		"/api/v1/settings", "/api/v1/mounts", "/api/v1/remotes",
		"/api/v1/files/", "/api/v1/events", "/api/v1/runs",
		"/api/v1/workflows", "/api/v1/workflow-definitions",
		"/api/v1/automations", "/api/v1/handoff", "/api/v1/queue/",
		"/api/v1/runtime", "/api/v1/external", "/api/v1/offline-copies",
		"/api/v1/logs/",
	}
	for _, r := range routes {
		concrete := instantiateRoutePath(r.path)
		if !taskEndpointAllowed(r.method, concrete) {
			continue
		}
		if r.method == http.MethodDelete || r.method == http.MethodPut {
			t.Fatalf("taskEndpointAllowed must never admit %s %s", r.method, r.path)
		}
		for _, prefix := range forbiddenTaskPrefixes {
			if strings.HasPrefix(r.path, prefix) {
				t.Fatalf("taskEndpointAllowed admitted forbidden route %s %s", r.method, r.path)
			}
		}
	}
}
