package project

import "testing"

func TestStableRanges(t *testing.T) {
	for _, test := range []struct {
		kind          dialect
		expr, ok, bad string
	}{
		{selector, "v22.4", "22.4.9", "22.5.0"},
		{selector, "22.x", "22.99.0", "23.0.0"},
		{exact, "9.1.0", "9.1.0", "9.1.1"},
		{npmRange, ">= 20 <23", "22.0.4", "23.0.0"},
		{npmRange, "<=20", "20.99.99", "21.0.0"},
		{npmRange, ">20", "21.0.0", "20.9.0"},
		{npmRange, "18.x || >=22.2.0 <23", "18.4.0", "20.2.1"},
		{npmRange, "^22.1.0 || 24.x", "24.2.0", "23.0.0"},
		{npmRange, "^0.2.1", "0.2.9", "0.3.0"},
		{npmRange, "^0.0.3", "0.0.3", "0.0.4"},
		{npmRange, "^0.0", "0.0.3", "0.1.0"},
		{npmRange, "~1.2.3", "1.2.4", "1.3.0"},
		{npmRange, "18.2 - 20.4", "20.4.99", "20.5.0"},
		{pep440, ">=3.10, < 3.14, !=3.12.*", "3.11.8", "3.12.9"},
		{pep440, "~=3.10", "3.14.2", "4.0.0"},
		{pep440, "~=3.10.2", "3.10.3", "3.11.0"},
		{pep440, "==3.12", "3.12.0", "3.12.1"},
		{pep440, "==3.12.*", "3.12.8", "3.13.0"},
		{pep440, ">3.12", "3.12.1", "3.12.0"},
	} {
		t.Run(test.expr, func(t *testing.T) {
			r := Requirements{}
			r.add("node", "test", test.expr, test.kind)
			if got := r["node"].Evaluate(test.ok); got != "PASS" {
				t.Errorf("%s got %s", test.ok, got)
			}
			if got := r["node"].Evaluate(test.bad); got != "FAIL" {
				t.Errorf("%s got %s", test.bad, got)
			}
		})
	}
}

func TestUnsupportedAndConflicting(t *testing.T) {
	for kind, values := range map[dialect][]string{
		selector: {"lts/*", "system", "$(echo 20)", "20\n21", "22.1.2-beta.1", "*.2", "22.01"},
		exact:    {"9", "9.x", "^9.1.0"},
		npmRange: {"20 ||", "<=20, >=18", ">= 18.x.3", "garbage", ">=^3", "01.2.3"},
		pep440:   {"3.12", ">=3.11rc1", "==3.x.*", "==3.x", ">=3.10 || <3.8", "~3.10", "==3.11.*.5"},
	} {
		for _, expr := range values {
			r := Requirements{}
			r.add("node", "test", expr, kind)
			if r["node"].Evaluate("20.1.1") != "UNKNOWN" || r["node"][0].Expression != "" {
				t.Errorf("unsafe unsupported %q", expr)
			}
		}
	}
	r := Requirements{}
	r.add("node", "test", "^18 || ^22", npmRange)
	r.add("node", "other", "20", selector)
	if r["node"].Evaluate("24.0.0") != "CONFLICT" {
		t.Fatal(r)
	}
	r.add("python", "test", ">=3.12,<3.13", pep440)
	r.add("python", "other", "3.12", selector)
	if r.For("python3").Evaluate("3.14.0") != "FAIL" {
		t.Fatal("compatible declarations classified as conflicting")
	}
}
