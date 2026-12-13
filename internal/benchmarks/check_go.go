package benchmarks

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// These exercises run on desktops without an SDK. Type-check the submitted
// source, then evaluate only the small, deterministic subset in the prompt.
// Never import a host package, run init, invoke a compiler or execute a binary.
type exerciseImports struct{}

func (exerciseImports) Import(path string) (*types.Package, error) {
	str := types.Typ[types.String]
	var name string
	var params, results *types.Tuple
	arg := func(t types.Type) *types.Var { return types.NewVar(0, nil, "", t) }
	switch path {
	case "sort":
		name = "Strings"
		params = types.NewTuple(arg(types.NewSlice(str)))
	case "strings":
		name = "HasPrefix"
		params = types.NewTuple(arg(str), arg(str))
		results = types.NewTuple(arg(types.Typ[types.Bool]))
	default:
		return nil, fmt.Errorf("unsupported import")
	}
	p := types.NewPackage(path, path)
	p.Scope().Insert(types.NewFunc(0, p, name, types.NewSignatureType(nil, nil, nil, params, results, false)))
	p.MarkComplete()
	return p, nil
}

type kvEntry struct {
	value  string
	expiry int
}
type kvTable map[string]kvEntry
type goCase struct {
	functions map[string]*ast.FuncDecl
	variables map[*ast.Object]any
	data      kvTable
	budget    int
}
type tuple []any
type flow int

const (
	next flow = iota
	skip
	returned
)
const unsupportedScore = -1

type unsupported struct{}

func rejectSyntax() { panic(unsupported{}) }

// Unsupported submissions are unscored. Invalid indexing and bad return
// values fail the exercise. Neither can terminate the benchmark worker.
func checkGo(dir, file, packageName string, check func(*goCase) bool) (score float64, pass bool, note string) {
	defer func() {
		if e := recover(); e != nil {
			if _, ok := e.(unsupported); ok {
				score, pass, note = unsupportedScore, false, "Проверка не поддерживает эту конструкцию Go"
				return
			}
			score, pass, note = 0, false, "invalid operation on a test input"
		}
	}()
	raw, err := artifact(dir, file)
	if err != nil || len(raw) > 16384 {
		return 0, false, "source missing or too large"
	}
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, file, raw, 0)
	if err != nil || f.Name.Name != packageName {
		return 0, false, "invalid Go source or package"
	}
	c := &goCase{functions: map[string]*ast.FuncDecl{}, budget: 12000}
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Name.Name == "init" || d.Body == nil || c.functions[d.Name.Name] != nil {
				rejectSyntax()
			}
			c.functions[d.Name.Name] = d
		case *ast.GenDecl:
			if d.Tok != token.IMPORT && d.Tok != token.TYPE {
				rejectSyntax()
			}
		}
	}
	for _, imp := range f.Imports {
		if imp.Name != nil || imp.Path.Value != "\"sort\"" && imp.Path.Value != "\"strings\"" {
			rejectSyntax()
		}
	}
	if !validGoInterface(f, packageName, c.functions) {
		return 0, false, "exercise interface changed"
	}
	config := types.Config{Importer: exerciseImports{}, GoVersion: "go1.22"}
	if _, err := config.Check(packageName, fs, []*ast.File{f}, nil); err != nil {
		return 0, false, "Go type check failed"
	}
	if !check(c) {
		return 0, false, "behavioral check failed"
	}
	return 100, true, "all behavioral checks passed"
}

func verifyFIFO(dir, _ string) (float64, bool, string) {
	return checkGo(dir, "queue.go", "queue", func(c *goCase) bool {
		for _, items := range [][]string{nil, {}, {"one"}, {"last", "first"}, {"", "b", "a"}, {"z", "g", "g", "n"}} {
			v := c.call("PopOldest", items)
			if len(v) != 3 || v[2] != (len(items) > 0) {
				return false
			}
			if len(items) == 0 {
				if v[0] != "" || len(stringList(v[1])) != 0 {
					return false
				}
				continue
			}
			if v[0] != items[0] || !slices.Equal(stringList(v[1]), items[1:]) {
				return false
			}
		}
		return true
	})
}

func verifyKV(dir, _ string) (float64, bool, string) {
	return checkGo(dir, "store.go", "minikv", func(c *goCase) bool {
		c.data = kvTable{"z": {"alive", 0}, "abc": {"older", 4}, "aba": {"first", 0}, "ab": {"other", 9}, "a": {"second", 5}, "aa": {"", 6}, "b": {"third", 5}, "neg": {"negative", -3}}
		for _, n := range []int{0, 4, 5, 6, 10} {
			for _, key := range []string{"z", "abc", "aba", "ab", "a", "aa", "b", "neg", "missing"} {
				e, ok := c.data[key]
				ok = ok && (e.expiry <= 0 || e.expiry > n)
				got := c.call("Get", key, n)
				if len(got) != 2 || got[1] != ok || ok && got[0] != e.value || !ok && got[0] != "" {
					return false
				}
			}
			for _, prefix := range []string{"", "a", "ab", "b", "not-present", "abc"} {
				var want []string
				for k, e := range c.data {
					if strings.HasPrefix(k, prefix) && (e.expiry <= 0 || e.expiry > n) {
						want = append(want, k)
					}
				}
				sort.Strings(want)
				got := c.call("KeysWithPrefix", prefix, n)
				if len(got) != 1 || !slices.Equal(stringList(got[0]), want) {
					return false
				}
			}
		}
		return true
	})
}

func stringList(v any) []string {
	if v == nil {
		return nil
	}
	return v.([]string)
}
func (c *goCase) call(name string, args ...any) tuple {
	fn := c.functions[name]
	if fn == nil {
		return nil
	}
	prev := c.variables
	c.variables = make(map[*ast.Object]any)
	defer func() { c.variables = prev }()
	if fn.Recv != nil {
		c.variables[fn.Recv.List[0].Names[0].Obj] = c.data
	}
	i := 0
	for _, p := range fn.Type.Params.List {
		for _, id := range p.Names {
			c.variables[id.Obj] = args[i]
			i++
		}
	}
	if i != len(args) {
		return nil
	}
	v, _ := c.block(fn.Body.List)
	return v
}

func (c *goCase) set(target ast.Expr, v any) {
	id, ok := target.(*ast.Ident)
	if !ok {
		rejectSyntax()
	}
	if id.Name != "_" {
		c.variables[id.Obj] = v
	}
}
func (c *goCase) block(body []ast.Stmt) (tuple, flow) {
	for _, s := range body {
		c.budget--
		if c.budget < 0 {
			rejectSyntax()
		}
		switch t := s.(type) {
		case *ast.ReturnStmt:
			var result tuple
			for _, e := range t.Results {
				result = append(result, c.value(e))
			}
			return result, returned
		case *ast.AssignStmt:
			if t.Tok != token.DEFINE && t.Tok != token.ASSIGN {
				rejectSyntax()
			}
			if id, ok := t.Lhs[0].(*ast.Ident); ok && len(t.Lhs) == 1 && id.Name == "_" {
				continue
			}
			var values tuple
			for _, e := range t.Rhs {
				if idx, ok := e.(*ast.IndexExpr); ok && len(t.Lhs) == 2 && len(t.Rhs) == 1 {
					entry, found := c.value(idx.X).(kvTable)[c.value(idx.Index).(string)]
					values = tuple{entry, found}
				} else if v := c.value(e); v != nil {
					if vs, ok := v.(tuple); ok {
						values = append(values, vs...)
					} else {
						values = append(values, v)
					}
				} else {
					values = append(values, nil)
				}
			}
			for i, l := range t.Lhs {
				c.set(l, values[i])
			}
		case *ast.DeclStmt:
			for _, sp := range t.Decl.(*ast.GenDecl).Specs {
				v := sp.(*ast.ValueSpec)
				for i, id := range v.Names {
					if len(v.Values) > 0 {
						c.set(id, c.value(v.Values[i]))
					} else {
						c.set(id, []string(nil))
					}
				}
			}
		case *ast.ExprStmt:
			c.value(t.X)
		case *ast.BlockStmt:
			if v, f := c.block(t.List); f != next {
				return v, f
			}
		case *ast.IfStmt:
			if t.Init != nil {
				c.block([]ast.Stmt{t.Init})
			}
			var branch []ast.Stmt
			if c.value(t.Cond).(bool) {
				branch = t.Body.List
			} else if t.Else != nil {
				branch = []ast.Stmt{t.Else}
			}
			if v, f := c.block(branch); f != next {
				return v, f
			}
		case *ast.RangeStmt:
			data := c.value(t.X).(kvTable)
			var keys []string
			for k := range data {
				keys = append(keys, k)
			}
			sort.Sort(sort.Reverse(sort.StringSlice(keys)))
			for _, key := range keys {
				if t.Key != nil {
					c.set(t.Key, key)
				}
				if t.Value != nil {
					c.set(t.Value, data[key])
				}
				if v, f := c.block(t.Body.List); f == returned {
					return v, f
				}
			}
		case *ast.BranchStmt:
			if t.Tok == token.CONTINUE && t.Label == nil {
				return nil, skip
			}
			rejectSyntax()
		default:
			rejectSyntax()
		}
	}
	return nil, next
}

func (c *goCase) value(e ast.Expr) any {
	c.budget--
	if c.budget < 0 {
		rejectSyntax()
	}
	switch x := e.(type) {
	case *ast.Ident:
		if v, ok := c.variables[x.Obj]; ok {
			return v
		}
		switch x.Name {
		case "true":
			return true
		case "false":
			return false
		case "nil":
			return nil
		}
	case *ast.BasicLit:
		switch x.Kind {
		case token.STRING:
			s, _ := strconv.Unquote(x.Value)
			return s
		case token.INT:
			n, err := strconv.ParseInt(x.Value, 0, 32)
			if err == nil {
				return int(n)
			}
		}
	case *ast.ParenExpr:
		return c.value(x.X)
	case *ast.CompositeLit:
		if len(x.Elts) == 0 {
			return []string{}
		}
	case *ast.UnaryExpr:
		if x.Op == token.NOT {
			return !c.value(x.X).(bool)
		}
	case *ast.SelectorExpr:
		v := c.value(x.X)
		switch x.Sel.Name {
		case "data":
			return v.(kvTable)
		case "Value":
			return v.(kvEntry).value
		case "ExpiresAt":
			return v.(kvEntry).expiry
		}
	case *ast.IndexExpr:
		switch v := c.value(x.X).(type) {
		case kvTable:
			return v[c.value(x.Index).(string)]
		case []string:
			return v[c.value(x.Index).(int)]
		}
	case *ast.SliceExpr:
		if x.Slice3 {
			rejectSyntax()
		}
		v := c.value(x.X)
		lo, hi := 0, length(v)
		if x.Low != nil {
			lo = c.value(x.Low).(int)
		}
		if x.High != nil {
			hi = c.value(x.High).(int)
		}
		if s, ok := v.(string); ok {
			return s[lo:hi]
		}
		return stringList(v)[lo:hi]
	case *ast.BinaryExpr:
		a := c.value(x.X)
		if x.Op == token.LAND {
			return a.(bool) && c.value(x.Y).(bool)
		}
		if x.Op == token.LOR {
			return a.(bool) || c.value(x.Y).(bool)
		}
		b := c.value(x.Y)
		switch x.Op {
		case token.EQL:
			return a == b
		case token.NEQ:
			return a != b
		case token.LEQ:
			return a.(int) <= b.(int)
		case token.LSS:
			return a.(int) < b.(int)
		case token.GTR:
			return a.(int) > b.(int)
		case token.GEQ:
			return a.(int) >= b.(int)
		case token.SUB:
			return a.(int) - b.(int)
		case token.ADD:
			return a.(int) + b.(int)
		}
	case *ast.CallExpr:
		var args []any
		for _, arg := range x.Args {
			args = append(args, c.value(arg))
		}
		switch fn := x.Fun.(type) {
		case *ast.Ident:
			switch fn.Name {
			case "len":
				return length(args[0])
			case "make":
				if len(args) >= 2 && args[1] == 0 {
					return []string{}
				}
			case "append":
				if len(args) == 2 {
					return append(stringList(args[0]), args[1].(string))
				}
			}
		case *ast.SelectorExpr:
			switch fn.Sel.Name {
			case "Strings":
				sort.Strings(stringList(args[0]))
				return nil
			case "HasPrefix":
				return strings.HasPrefix(args[0].(string), args[1].(string))
			case "Get":
				return c.call("Get", args...)
			}
		}
	case *ast.ArrayType:
		return nil
	}
	rejectSyntax()
	return nil
}
func length(v any) int {
	switch val := v.(type) {
	case string:
		return len(val)
	case kvTable:
		return len(val)
	case []string:
		return len(val)
	}
	rejectSyntax()
	return 0
}

// Compare the public signatures and immutable starter declarations without
// depending on whitespace, comments or the parameter names in the repair.
func validGoInterface(file *ast.File, pkg string, funcs map[string]*ast.FuncDecl) bool {
	signature := func(fields *ast.FieldList) string {
		var parts []string
		if fields != nil {
			for _, field := range fields.List {
				for i := 0; i < max(1, len(field.Names)); i++ {
					parts = append(parts, goText(field.Type))
				}
			}
		}
		return strings.Join(parts, ",")
	}
	matches := func(name, recv, in, out string) bool {
		fn := funcs[name]
		return fn != nil && fn.Type.TypeParams == nil && signature(fn.Recv) == recv && signature(fn.Type.Params) == in && signature(fn.Type.Results) == out
	}
	if pkg == "queue" {
		return matches("PopOldest", "", "[]string", "string,[]string,bool")
	}
	if !matches("Get", "*Store", "string,int64", "string,bool") || !matches("KeysWithPrefix", "*Store", "string,int64", "[]string") {
		return false
	}
	starter, err := parser.ParseFile(token.NewFileSet(), "store.go", storeStarter, 0)
	if err != nil {
		return false
	}
	declarations := func(f *ast.File) map[string]string {
		out := map[string]string{}
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Name.Name == "New" || d.Name.Name == "Set" {
					out[d.Name.Name] = goText(d)
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					if t, ok := spec.(*ast.TypeSpec); ok && (t.Name.Name == "Entry" || t.Name.Name == "Store") {
						out[t.Name.Name] = goText(t)
					}
				}
			}
		}
		return out
	}
	got := declarations(file)
	for name, want := range declarations(starter) {
		if got[name] != want {
			return false
		}
	}
	return true
}

func goText(n ast.Node) string {
	var out strings.Builder
	if err := format.Node(&out, token.NewFileSet(), n); err != nil {
		rejectSyntax()
	}
	return out.String()
}
