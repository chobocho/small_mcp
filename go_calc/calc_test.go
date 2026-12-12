package main

import (
	"math"
	"testing"
)

func TestEval(t *testing.T) {
	cases := []struct {
		expr string
		deg  bool
		want float64
	}{
		{"1+2*3", false, 7},
		{"(1+2)*3", false, 9},
		{"2^3^2", false, 512},
		{"-2^2", false, -4},
		{"10 % 3", false, 1},
		{"sqrt(16)", false, 4},
		{"cbrt(27)", false, 3},
		{"sin(pi/2)", false, 1},
		{"sin(90)", true, 1},
		{"cos(60)", true, 0.5},
		{"atan2(1,1)", true, 45},
		{"ln(e)", false, 1},
		{"log(8, 2)", false, 3},
		{"log10(1000)", false, 3},
		{"log2(1024)", false, 10},
		{"exp(0)", false, 1},
		{"max(1, 5, 3)", false, 5},
		{"fact(5)", false, 120},
		{"1.5e3 + 2E-1", false, 1500.2},
		{"hypot(3,4)", false, 5},
	}
	for _, c := range cases {
		got, err := Eval(c.expr, c.deg)
		if err != nil {
			t.Errorf("%s: unexpected error %v", c.expr, err)
			continue
		}
		if math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s = %v, want %v", c.expr, got, c.want)
		}
	}
}

func TestEvalErrors(t *testing.T) {
	for _, e := range []string{"1/0", "sqrt(-1)", "foo(1)", "(1+2", "1+", "x", "log(1,2,3)"} {
		if _, err := Eval(e, false); err == nil {
			t.Errorf("%s: expected error", e)
		}
	}
}

func TestCalc(t *testing.T) {
	cases := []struct {
		expr   string
		deg    bool
		digits int
		want   string
	}{
		// A: noise snapped to 0, genuine small values kept
		{"sin(pi)", false, 0, "0"},
		{"cos(pi/2)", false, 0, "0"},
		{"tan(180)", true, 0, "0"},
		{"0.1+0.2-0.3", false, 0, "0"},
		{"0.1+0.2", false, 0, "0.3"},
		{"1e-15", false, 0, "1e-15"},
		{"6.62607015e-34", false, 0, "6.62607015e-34"},
		{"sin(1e-20)", false, 0, "1e-20"},
		{"1e-20 * 1e10", false, 0, "1e-10"},
		{"-0.0", false, 0, "0"},
		// A: digits option
		{"pi", false, 0, "3.14159265358979"},
		{"pi", false, 5, "3.1416"},
		{"pi", false, 17, "3.1415926535897931"},
		{"0.1+0.2", false, 17, "0.30000000000000004"},
		// B: exact integers
		{"2^53+1", false, 0, "9007199254740993"},
		{"fact(25)", false, 0, "15511210043330985984000000"},
		{"2^100", false, 0, "1267650600228229401496703205376"},
		{"-7 % 3", false, 0, "-1"},
		{"10/2", false, 0, "5"},
		{"max(3, 2^70)", false, 0, "1180591620717411303424"},
		// postfix factorial
		{"10!", false, 0, "3628800"},
		{"0!", false, 0, "1"},
		{"(2+3)!", false, 0, "120"},
		{"-3!", false, 0, "-6"},
		{"2^3!", false, 0, "64"},
		{"3!^2", false, 0, "36"},
		{"3!!", false, 0, "720"},
		{"2*3! + 1", false, 0, "13"},
		{"25!", false, 0, "15511210043330985984000000"},
		// B: falls back to float when not an exact integer
		{"7/2", false, 0, "3.5"},
		{"2^-1", false, 0, "0.5"},
		{"2^0.5", false, 0, "1.4142135623731"},
		{"2^5000", false, 0, "+Inf"}, // above maxIntBits
		{"1.0+1", false, 0, "2"},
	}
	for _, c := range cases {
		got, err := Calc(c.expr, c.deg, c.digits)
		if err != nil {
			t.Errorf("%s: unexpected error %v", c.expr, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s (digits=%d) = %s, want %s", c.expr, c.digits, got, c.want)
		}
	}
	for _, bad := range []string{"1/0", "(-1)!", "2.5!", "!3"} {
		if _, err := Calc(bad, false, 0); err == nil {
			t.Errorf("%s: expected error", bad)
		}
	}
}
