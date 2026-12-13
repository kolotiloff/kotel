package benchmarks

import (
	"math"

	a "github.com/go-python/gpython/ast"
	"github.com/go-python/gpython/parser"
	"github.com/go-python/gpython/py"
)

// Parse only. No Python VM, imports, method dispatch or host capabilities.
// The exercise has just a numeric state, comparisons and two exit kinds.
type bucketFrame struct {
	self     map[string]float64
	locals   map[string]float64
	receiver string
}
type invalidCost struct{}

func verifyBucket(dir, _ string) (score float64, pass bool, note string) {
	defer func() {
		if recover() != nil {
			score, pass, note = unsupportedScore, false, "Проверка не поддерживает эту конструкцию Python"
		}
	}()
	raw, err := artifact(dir, "rate_limiter.py")
	if err != nil || len(raw) > 16384 {
		return 0, false, "source missing or too large"
	}
	module, err := parser.ParseString(string(raw), py.ExecMode)
	if err != nil {
		return 0, false, "invalid Python"
	}
	body := module.(*a.Module).Body
	if len(body) != 1 {
		rejectSyntax()
	}
	class := body[0].(*a.ClassDef)
	if class.Name != "TokenBucket" || len(class.Bases)+len(class.DecoratorList)+len(class.Keywords) != 0 {
		rejectSyntax()
	}
	methods := map[string]*a.FunctionDef{}
	for _, statement := range class.Body {
		fn := statement.(*a.FunctionDef)
		if len(fn.DecoratorList) > 0 || len(fn.Args.Args) != 3 || len(fn.Args.Kwonlyargs) > 0 || fn.Args.Vararg != nil || fn.Args.Kwarg != nil || methods[string(fn.Name)] != nil {
			rejectSyntax()
		}
		methods[string(fn.Name)] = fn
	}
	init, allow := methods["__init__"], methods["allow"]
	if init == nil || allow == nil || len(methods) != 2 || len(allow.Args.Defaults) != 1 {
		return 0, false, "bucket interface changed"
	}
	b := &bucketFrame{self: map[string]float64{}}
	if b.eval(allow.Args.Defaults[0]) != 1.0 {
		return 0, false, "wrong default cost"
	}
	for _, cfg := range [][2]float64{{3, 1}, {7, 0.5}} {
		cap, rate := cfg[0], cfg[1]
		b.self = map[string]float64{}
		if b.call(init, cap, rate) != nil || b.self["tokens"] != cap || b.self["capacity"] != cap || b.self["refill_per_sec"] != rate || b.self["last_ts"] != 0 {
			return 0, false, "invalid initialization"
		}
		tokens, last := cap, 0.0
		for _, step := range [][2]float64{{0, 1}, {0, cap}, {10, cap}, {9, 1}, {10, 1}, {11, 0.5}, {10, 1}, {14, 1}, {13, 1}, {14, 2}, {30, 0}, {32, -1}, {31, cap}, {31, 1}} {
			now, cost := step[0], step[1]
			var want any = invalidCost{}
			if cost > 0 {
				tokens = min(cap, tokens+max(0, now-last)*rate)
				last = max(now, last)
				want = tokens >= cost
				if want == true {
					tokens -= cost
				}
			}
			got := b.call(allow, now, cost)
			if got != want || b.self["last_ts"] != last || b.self["tokens"] != tokens {
				return 0, false, "incorrect balance, time or rejection"
			}
		}
	}
	return 100, true, "capacity, backward time, refill and invalid costs verified"
}

func (b *bucketFrame) call(fn *a.FunctionDef, x, y float64) any {
	args := fn.Args.Args
	b.receiver = string(args[0].Arg)
	b.locals = map[string]float64{string(args[1].Arg): x, string(args[2].Arg): y}
	return b.block(fn.Body)
}

func (b *bucketFrame) variable(e a.Expr) (map[string]float64, string) {
	switch x := e.(type) {
	case *a.Name:
		return b.locals, string(x.Id)
	case *a.Attribute:
		if string(x.Value.(*a.Name).Id) == b.receiver {
			return b.self, string(x.Attr)
		}
	}
	rejectSyntax()
	return nil, ""
}

func (b *bucketFrame) block(body []a.Stmt) any {
	for _, stmt := range body {
		switch s := stmt.(type) {
		case *a.Assign:
			if len(s.Targets) != 1 {
				rejectSyntax()
			}
			vars, key := b.variable(s.Targets[0])
			vars[key] = b.eval(s.Value).(float64)
		case *a.AugAssign:
			vars, key := b.variable(s.Target)
			vars[key] = arithmetic(s.Op, b.eval(s.Target).(float64), b.eval(s.Value).(float64))
		case *a.If:
			branch := s.Orelse
			if b.eval(s.Test).(bool) {
				branch = s.Body
			}
			if out := b.block(branch); out != nil {
				return out
			}
		case *a.Return:
			return b.eval(s.Value)
		case *a.Raise:
			e := s.Exc
			if call, ok := e.(*a.Call); ok {
				e = call.Func
			}
			if e.(*a.Name).Id != "ValueError" {
				rejectSyntax()
			}
			return invalidCost{}
		case *a.ExprStmt:
			if _, ok := s.Value.(*a.Str); !ok {
				rejectSyntax()
			}
		default:
			rejectSyntax()
		}
	}
	return nil
}
func arithmetic(op a.OperatorNumber, l, r float64) float64 {
	switch op {
	case a.Add:
		return l + r
	case a.Sub:
		return l - r
	case a.Mult:
		return l * r
	case a.Div:
		if r != 0 {
			return l / r
		}
	}
	rejectSyntax()
	return 0
}

func (b *bucketFrame) eval(expr a.Expr) any {
	switch x := expr.(type) {
	case *a.Num:
		switch n := x.N.(type) {
		case py.Int:
			return float64(n)
		case py.Float:
			return float64(n)
		}
	case *a.NameConstant:
		return bool(x.Value.(py.Bool))
	case *a.Name, *a.Attribute:
		vars, key := b.variable(expr)
		if val, ok := vars[key]; ok {
			return val
		}
	case *a.BinOp:
		return arithmetic(x.Op, b.eval(x.Left).(float64), b.eval(x.Right).(float64))
	case *a.IfExp:
		if b.eval(x.Test).(bool) {
			return b.eval(x.Body)
		}
		return b.eval(x.Orelse)
	case *a.UnaryOp:
		if x.Op == a.USub {
			return -b.eval(x.Operand).(float64)
		}
		if x.Op == a.Not {
			return !b.eval(x.Operand).(bool)
		}
	case *a.Compare:
		if len(x.Ops) != 1 {
			rejectSyntax()
		}
		l, r := b.eval(x.Left).(float64), b.eval(x.Comparators[0]).(float64)
		switch x.Ops[0] {
		case a.Lt:
			return l < r
		case a.LtE:
			return l <= r
		case a.Gt:
			return l > r
		case a.GtE:
			return l >= r
		case a.Eq:
			return l == r
		case a.NotEq:
			return l != r
		}
	case *a.Call:
		name := x.Func.(*a.Name).Id
		if len(x.Keywords) != 0 || x.Starargs != nil || x.Kwargs != nil {
			rejectSyntax()
		}
		if name == "float" && len(x.Args) == 1 {
			return b.eval(x.Args[0]).(float64)
		}
		if len(x.Args) != 2 {
			rejectSyntax()
		}
		l, r := b.eval(x.Args[0]).(float64), b.eval(x.Args[1]).(float64)
		if name == "min" {
			return math.Min(l, r)
		}
		if name == "max" {
			return math.Max(l, r)
		}
	}
	rejectSyntax()
	return nil
}
