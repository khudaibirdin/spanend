package main

import (
	"go/ast"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/singlechecker"
)

func main() {
	singlechecker.Main(SpanAnalyzer)
}

var SpanAnalyzer = &analysis.Analyzer{
	Name: "spancheck",
	Doc:  "checks that span.End() is called via defer in functions using StartTracer",
	Run:  run,
}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}

			analyzeFunction(pass, fn)
		}
	}
	return nil, nil
}

func analyzeFunction(pass *analysis.Pass, fn *ast.FuncDecl) {
	var spanNames []string

	// 🔍 ищем span := StartTracer(...)
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}

		if len(assign.Rhs) == 1 {
			if call, ok := assign.Rhs[0].(*ast.CallExpr); ok {
				if isStartTracerCall(call) {

					// берем последний LHS (span)
					if len(assign.Lhs) > 0 {
						if ident, ok := assign.Lhs[len(assign.Lhs)-1].(*ast.Ident); ok {
							spanNames = append(spanNames, ident.Name)
						}
					}
				}
			}
		}

		return true
	})

	if len(spanNames) == 0 {
		return
	}

	checkSpanEndUsage(pass, fn, spanNames)
}

func isStartTracerCall(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}

	return sel.Sel.Name == "StartTracer"
}

func checkSpanEndUsage(pass *analysis.Pass, fn *ast.FuncDecl, spanNames []string) {
	spanSet := make(map[string]struct{})
	for _, name := range spanNames {
		spanSet[name] = struct{}{}
	}

	hasEnd := false

	ast.Inspect(fn.Body, func(n ast.Node) bool {

		// ✅ defer span.End()
		if deferStmt, ok := n.(*ast.DeferStmt); ok {
			if isSpanEndCall(deferStmt.Call, spanSet) {
				hasEnd = true
				return true
			}
		}

		// ❌ обычный span.End()
		if exprStmt, ok := n.(*ast.ExprStmt); ok {
			if call, ok := exprStmt.X.(*ast.CallExpr); ok {
				if isSpanEndCall(call, spanSet) {
					hasEnd = true
					return true
				}
			}
		}

		return true
	})

	// ❗ если вообще нет defer span.End()
	if !hasEnd {
		pass.Reportf(fn.Pos(), "span из StartTracer должен завершаться через defer или span.End()")
	}
}

func isSpanEndCall(call *ast.CallExpr, spanSet map[string]struct{}) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}

	if sel.Sel.Name != "End" {
		return false
	}

	ident, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}

	_, exists := spanSet[ident.Name]
	return exists
}
