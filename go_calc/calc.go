package main

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode"
)

// ---------------------------------------------------------------------------
// AST
// ---------------------------------------------------------------------------

type node interface{}

type numNode struct {
	text string // original literal, used by exact-integer mode
	val  float64
}
type identNode struct{ name string } // constant
type negNode struct{ x node }
type binNode struct {
	op   byte
	l, r node
}
type callNode struct {
	name string
	args []node
}

// ---------------------------------------------------------------------------
// Parser
//   expr   := term (('+' | '-') term)*
//   term   := unary (('*' | '/' | '%') unary)*
//   unary  := ('-' | '+') unary | power
//   power  := postfix ('^' unary)?       // right-assoc, -2^2 = -4
//   postfix := atom '!'*                 // factorial: -3! = -6, 2^3! = 64
//   atom   := number | ident | ident '(' args ')' | '(' expr ')'
// ---------------------------------------------------------------------------

type parser struct {
	s   string
	pos int
}

func parse(expr string) (node, error) {
	p := &parser{s: expr}
	n, err := p.expr()
	if err != nil {
		return nil, err
	}
	p.skip()
	if p.pos < len(p.s) {
		return nil, fmt.Errorf("unexpected %q at %d", p.s[p.pos], p.pos)
	}
	return n, nil
}

func (p *parser) skip() {
	for p.pos < len(p.s) && unicode.IsSpace(rune(p.s[p.pos])) {
		p.pos++
	}
}

func (p *parser) peek() byte {
	p.skip()
	if p.pos < len(p.s) {
		return p.s[p.pos]
	}
	return 0
}

func (p *parser) expr() (node, error) {
	n, err := p.term()
	if err != nil {
		return nil, err
	}
	for {
		op := p.peek()
		if op != '+' && op != '-' {
			return n, nil
		}
		p.pos++
		r, err := p.term()
		if err != nil {
			return nil, err
		}
		n = &binNode{op, n, r}
	}
}

func (p *parser) term() (node, error) {
	n, err := p.unary()
	if err != nil {
		return nil, err
	}
	for {
		op := p.peek()
		if op != '*' && op != '/' && op != '%' {
			return n, nil
		}
		p.pos++
		r, err := p.unary()
		if err != nil {
			return nil, err
		}
		n = &binNode{op, n, r}
	}
}

func (p *parser) unary() (node, error) {
	switch p.peek() {
	case '-':
		p.pos++
		x, err := p.unary()
		if err != nil {
			return nil, err
		}
		return &negNode{x}, nil
	case '+':
		p.pos++
		return p.unary()
	}
	return p.power()
}

func (p *parser) power() (node, error) {
	base, err := p.postfix()
	if err != nil {
		return nil, err
	}
	if p.peek() == '^' {
		p.pos++
		exp, err := p.unary()
		if err != nil {
			return nil, err
		}
		return &binNode{'^', base, exp}, nil
	}
	return base, nil
}

// postfix parses an atom followed by any number of '!' (factorial).
// n! is the same node as fact(n), so it shares the exact-integer path.
func (p *parser) postfix() (node, error) {
	n, err := p.atom()
	if err != nil {
		return nil, err
	}
	for p.peek() == '!' {
		p.pos++
		n = &callNode{"fact", []node{n}}
	}
	return n, nil
}

func (p *parser) atom() (node, error) {
	c := p.peek()
	switch {
	case c == '(':
		p.pos++
		n, err := p.expr()
		if err != nil {
			return nil, err
		}
		if p.peek() != ')' {
			return nil, fmt.Errorf("missing ')' at %d", p.pos)
		}
		p.pos++
		return n, nil
	case c == '.' || (c >= '0' && c <= '9'):
		return p.number()
	case unicode.IsLetter(rune(c)) || c == '_':
		return p.ident()
	case c == 0:
		return nil, fmt.Errorf("unexpected end of expression")
	}
	return nil, fmt.Errorf("unexpected %q at %d", c, p.pos)
}

func (p *parser) number() (node, error) {
	start := p.pos
	for p.pos < len(p.s) && (p.s[p.pos] == '.' || (p.s[p.pos] >= '0' && p.s[p.pos] <= '9')) {
		p.pos++
	}
	// scientific notation: 1e10, 2.5E-3
	if p.pos < len(p.s) && (p.s[p.pos] == 'e' || p.s[p.pos] == 'E') {
		q := p.pos + 1
		if q < len(p.s) && (p.s[q] == '+' || p.s[q] == '-') {
			q++
		}
		if q < len(p.s) && p.s[q] >= '0' && p.s[q] <= '9' {
			for q < len(p.s) && p.s[q] >= '0' && p.s[q] <= '9' {
				q++
			}
			p.pos = q
		}
	}
	text := p.s[start:p.pos]
	v, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return nil, fmt.Errorf("bad number %q", text)
	}
	return &numNode{text, v}, nil
}

func (p *parser) ident() (node, error) {
	start := p.pos
	for p.pos < len(p.s) && (unicode.IsLetter(rune(p.s[p.pos])) || unicode.IsDigit(rune(p.s[p.pos])) || p.s[p.pos] == '_') {
		p.pos++
	}
	name := strings.ToLower(p.s[start:p.pos])

	if p.peek() != '(' {
		if _, ok := constants[name]; ok {
			return &identNode{name}, nil
		}
		return nil, fmt.Errorf("unknown identifier %q", name)
	}
	p.pos++ // '('
	var args []node
	if p.peek() != ')' {
		for {
			a, err := p.expr()
			if err != nil {
				return nil, err
			}
			args = append(args, a)
			if p.peek() == ',' {
				p.pos++
				continue
			}
			break
		}
	}
	if p.peek() != ')' {
		return nil, fmt.Errorf("missing ')' after %s args", name)
	}
	p.pos++
	return &callNode{name, args}, nil
}

var constants = map[string]float64{
	"pi":  math.Pi,
	"e":   math.E,
	"tau": 2 * math.Pi,
	"phi": math.Phi,
	"inf": math.Inf(1),
}

// ---------------------------------------------------------------------------
// Float evaluation (float64, ~15-17 significant digits)
// ---------------------------------------------------------------------------

// cancelEps: results smaller than cancelEps*|operand| are indistinguishable
// from rounding noise of the operand (a few ULPs) and are snapped to 0.
// This makes sin(pi), 0.1+0.2-0.3 etc. return 0 while keeping genuinely
// small values such as 1e-15 or 6.6e-34 intact.
const cancelEps = 4 * 0x1p-52 // ~8.9e-16

type floatEval struct{ deg bool }

// Eval evaluates expr in float64. If deg is true, trig functions use degrees.
func Eval(expr string, deg bool) (float64, error) {
	n, err := parse(expr)
	if err != nil {
		return 0, err
	}
	return evalFloat(n, deg)
}

func evalFloat(n node, deg bool) (float64, error) {
	v, err := (&floatEval{deg}).eval(n)
	if err != nil {
		return 0, err
	}
	if math.IsNaN(v) {
		return 0, fmt.Errorf("result is NaN (domain error)")
	}
	return v, nil
}

func snap(r, scale float64) float64 {
	if math.Abs(r) <= cancelEps*math.Abs(scale) {
		return 0
	}
	return r
}

func (e *floatEval) eval(n node) (float64, error) {
	switch n := n.(type) {
	case *numNode:
		return n.val, nil
	case *identNode:
		return constants[n.name], nil
	case *negNode:
		v, err := e.eval(n.x)
		return -v, err
	case *binNode:
		l, err := e.eval(n.l)
		if err != nil {
			return 0, err
		}
		r, err := e.eval(n.r)
		if err != nil {
			return 0, err
		}
		switch n.op {
		case '+':
			return snap(l+r, math.Max(math.Abs(l), math.Abs(r))), nil
		case '-':
			return snap(l-r, math.Max(math.Abs(l), math.Abs(r))), nil
		case '*':
			return l * r, nil
		case '/':
			if r == 0 {
				return 0, fmt.Errorf("division by zero")
			}
			return l / r, nil
		case '%':
			if r == 0 {
				return 0, fmt.Errorf("modulo by zero")
			}
			return math.Mod(l, r), nil
		case '^':
			return math.Pow(l, r), nil
		}
	case *callNode:
		args := make([]float64, len(n.args))
		for i, a := range n.args {
			v, err := e.eval(a)
			if err != nil {
				return 0, err
			}
			args[i] = v
		}
		return e.call(n.name, args)
	}
	return 0, fmt.Errorf("internal: unknown node")
}

func (e *floatEval) call(name string, a []float64) (float64, error) {
	toRad := func(x float64) float64 {
		if e.deg {
			return x * math.Pi / 180
		}
		return x
	}
	fromRad := func(x float64) float64 {
		if e.deg {
			return x * 180 / math.Pi
		}
		return x
	}
	// trig: zero-crossings (sin(pi), cos(pi/2), ...) snap to exact 0
	trig := func(f func(float64) float64) func(float64) float64 {
		return func(x float64) float64 {
			r := toRad(x)
			return snap(f(r), r)
		}
	}
	need := func(k int) error {
		if len(a) != k {
			return fmt.Errorf("%s expects %d arg(s), got %d", name, k, len(a))
		}
		return nil
	}

	unary := map[string]func(float64) float64{
		"sin":   trig(math.Sin),
		"cos":   trig(math.Cos),
		"tan":   trig(math.Tan),
		"asin":  func(x float64) float64 { return fromRad(math.Asin(x)) },
		"acos":  func(x float64) float64 { return fromRad(math.Acos(x)) },
		"atan":  func(x float64) float64 { return fromRad(math.Atan(x)) },
		"sinh":  math.Sinh,
		"cosh":  math.Cosh,
		"tanh":  math.Tanh,
		"asinh": math.Asinh,
		"acosh": math.Acosh,
		"atanh": math.Atanh,
		"sqrt":  math.Sqrt,
		"cbrt":  math.Cbrt,
		"ln":    math.Log,
		"log10": math.Log10,
		"log2":  math.Log2,
		"exp":   math.Exp,
		"abs":   math.Abs,
		"floor": math.Floor,
		"ceil":  math.Ceil,
		"round": math.Round,
		"trunc": math.Trunc,
		"sign": func(x float64) float64 {
			switch {
			case x > 0:
				return 1
			case x < 0:
				return -1
			}
			return 0
		},
		"rad": func(x float64) float64 { return x * math.Pi / 180 },
		"deg": func(x float64) float64 { return x * 180 / math.Pi },
		"fact": func(x float64) float64 {
			if x < 0 || x != math.Trunc(x) {
				return math.NaN()
			}
			return math.Gamma(x + 1)
		},
	}
	if f, ok := unary[name]; ok {
		if err := need(1); err != nil {
			return 0, err
		}
		return f(a[0]), nil
	}

	switch name {
	case "log": // log(x) = natural log, log(x, base)
		if len(a) == 1 {
			return math.Log(a[0]), nil
		}
		if err := need(2); err != nil {
			return 0, err
		}
		return math.Log(a[0]) / math.Log(a[1]), nil
	case "pow":
		if err := need(2); err != nil {
			return 0, err
		}
		return math.Pow(a[0], a[1]), nil
	case "atan2":
		if err := need(2); err != nil {
			return 0, err
		}
		return fromRad(math.Atan2(a[0], a[1])), nil
	case "hypot":
		if err := need(2); err != nil {
			return 0, err
		}
		return math.Hypot(a[0], a[1]), nil
	case "min", "max":
		if len(a) == 0 {
			return 0, fmt.Errorf("%s expects at least 1 arg", name)
		}
		v := a[0]
		for _, x := range a[1:] {
			if name == "min" {
				v = math.Min(v, x)
			} else {
				v = math.Max(v, x)
			}
		}
		return v, nil
	}
	return 0, fmt.Errorf("unknown function %q", name)
}

// ---------------------------------------------------------------------------
// Exact integer evaluation (math/big)
// Used when the whole expression is integer literals with + - * / % ^,
// fact, abs, pow, min, max. Any non-integer step falls back to float.
// ---------------------------------------------------------------------------

// maxIntBits caps exact results (~1233 decimal digits) to bound output size.
const maxIntBits = 4096

var errNotInt = errors.New("not an integer expression")

func evalInt(n node) (*big.Int, error) {
	switch n := n.(type) {
	case *numNode:
		for _, c := range n.text {
			if c < '0' || c > '9' {
				return nil, errNotInt
			}
		}
		v, ok := new(big.Int).SetString(n.text, 10)
		if !ok {
			return nil, errNotInt
		}
		return v, nil
	case *negNode:
		v, err := evalInt(n.x)
		if err != nil {
			return nil, err
		}
		return v.Neg(v), nil
	case *binNode:
		l, err := evalInt(n.l)
		if err != nil {
			return nil, err
		}
		r, err := evalInt(n.r)
		if err != nil {
			return nil, err
		}
		return intBin(n.op, l, r)
	case *callNode:
		args := make([]*big.Int, len(n.args))
		for i, a := range n.args {
			v, err := evalInt(a)
			if err != nil {
				return nil, err
			}
			args[i] = v
		}
		return intCall(n.name, args)
	}
	return nil, errNotInt // constants (pi, e, ...) are not integers
}

func checkBits(v *big.Int) (*big.Int, error) {
	if v.BitLen() > maxIntBits {
		return nil, errNotInt
	}
	return v, nil
}

func intBin(op byte, l, r *big.Int) (*big.Int, error) {
	z := new(big.Int)
	switch op {
	case '+':
		return checkBits(z.Add(l, r))
	case '-':
		return checkBits(z.Sub(l, r))
	case '*':
		return checkBits(z.Mul(l, r))
	case '/':
		if r.Sign() == 0 {
			return nil, errNotInt // let float path report the error
		}
		q, m := new(big.Int).QuoRem(l, r, new(big.Int))
		if m.Sign() != 0 {
			return nil, errNotInt
		}
		return q, nil
	case '%':
		if r.Sign() == 0 {
			return nil, errNotInt
		}
		return z.Rem(l, r), nil // truncated, same sign rule as math.Mod
	case '^':
		return intPow(l, r)
	}
	return nil, errNotInt
}

func intPow(b, e *big.Int) (*big.Int, error) {
	if e.Sign() < 0 || !e.IsInt64() {
		return nil, errNotInt
	}
	// |b| in {0,1}: trivial; otherwise estimate size before computing.
	if b.CmpAbs(big.NewInt(1)) > 0 && int64(b.BitLen()-1)*e.Int64() > maxIntBits {
		return nil, errNotInt
	}
	return checkBits(new(big.Int).Exp(b, e, nil))
}

func intCall(name string, a []*big.Int) (*big.Int, error) {
	switch name {
	case "fact":
		if len(a) != 1 || a[0].Sign() < 0 || !a[0].IsInt64() || a[0].Int64() > 1000 {
			return nil, errNotInt
		}
		return checkBits(new(big.Int).MulRange(1, a[0].Int64()))
	case "abs":
		if len(a) != 1 {
			return nil, errNotInt
		}
		return new(big.Int).Abs(a[0]), nil
	case "pow":
		if len(a) != 2 {
			return nil, errNotInt
		}
		return intPow(a[0], a[1])
	case "min", "max":
		if len(a) == 0 {
			return nil, errNotInt
		}
		v := a[0]
		for _, x := range a[1:] {
			if (name == "min" && x.Cmp(v) < 0) || (name == "max" && x.Cmp(v) > 0) {
				v = x
			}
		}
		return v, nil
	}
	return nil, errNotInt
}

// ---------------------------------------------------------------------------
// Public entry point
// ---------------------------------------------------------------------------

const DefaultDigits = 15

// Calc evaluates expr and returns a formatted result. Pure-integer
// expressions are computed exactly; everything else uses float64 and is
// printed with `digits` significant digits (1..17, 0 = default 15).
func Calc(expr string, deg bool, digits int) (string, error) {
	n, err := parse(expr)
	if err != nil {
		return "", err
	}
	if v, err := evalInt(n); err == nil {
		return v.String(), nil
	}
	f, err := evalFloat(n, deg)
	if err != nil {
		return "", err
	}
	return Format(f, digits), nil
}

// Format renders v with the given number of significant digits.
func Format(v float64, digits int) string {
	if digits <= 0 {
		digits = DefaultDigits
	}
	if digits > 17 {
		digits = 17
	}
	if v == 0 {
		v = 0 // normalize -0
	}
	return strconv.FormatFloat(v, 'g', digits, 64)
}
