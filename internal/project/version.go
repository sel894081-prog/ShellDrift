// Package project reads declarative runtime constraints. Only stable numeric
// releases are evaluated. Unsupported syntax must never become a mismatch.
package project

import (
	"regexp"
	"strconv"
	"strings"
)

// Each component is 0..9999. Half-open intervals let us distinguish
// disjoint requirements from a version that simply satisfies neither.
const infinity int64 = 1_000_000_000_000

type span struct{ lo, hi int64 }
type ranges []span

func (r ranges) intersect(s ranges) ranges {
	var out ranges
	for _, a := range r {
		for _, b := range s {
			v := span{max(a.lo, b.lo), min(a.hi, b.hi)}
			if v.lo < v.hi {
				out = append(out, v)
			}
		}
	}
	return out
}

func (r ranges) includes(v int64) bool {
	for _, s := range r {
		if s.lo <= v && v < s.hi {
			return true
		}
	}
	return false
}

var numeric = regexp.MustCompile(`^(0|[1-9][0-9]{0,3})$`)
var operator = regexp.MustCompile(`^(>=|<=|==|!=|~=|>|<|=|~|\^)?(.*)$`)
var ws = regexp.MustCompile(`(>=|<=|==|!=|~=|>|<|=|~|\^) +`)
var scale = [...]int64{infinity, 100000000, 10000, 1}

// A missing suffix in a selector means a prefix, e.g. 22 matches 22.x.
func number(s string) (v int64, n int, wild bool, ok bool) {
	parts := strings.Split(s, ".")
	if len(parts) > 3 {
		return
	}
	for _, part := range parts {
		if part == "x" || part == "X" || part == "*" {
			wild = true
			continue
		}
		if wild || !numeric.MatchString(part) {
			return
		}
		digit, _ := strconv.Atoi(part)
		n++
		v += int64(digit) * scale[n]
	}
	return v, n, wild, true
}

type dialect int

const (
	selector dialect = iota // .nvmrc, .node-version, .python-version, .tool-versions
	npmRange
	pep440
	exact
)

func term(expr string, kind dialect) (ranges, bool) {
	m := operator.FindStringSubmatch(expr)
	if m == nil {
		return nil, false
	}
	op, value := m[1], m[2]
	if kind != pep440 && kind != exact {
		value = strings.TrimPrefix(value, "v")
	}
	v, n, wild, ok := number(value)
	if !ok {
		return nil, false
	}
	end := v + scale[n]
	if kind == selector || kind == exact {
		if op != "" || n == 0 || kind == exact && (n != 3 || wild) {
			return nil, false
		}
		return ranges{{v, end}}, true
	}
	if kind == pep440 {
		if n == 0 || op == "" || op == "=" || op == "^" || op == "~" {
			return nil, false
		}
		if wild {
			if (op != "==" && op != "!=") || !strings.HasSuffix(value, ".*") || strings.Count(value, "*") != 1 || strings.ContainsAny(value, "xX") {
				return nil, false
			}
		} else {
			end = v + 1
		}
	} else if op == "==" || op == "!=" || op == "~=" || n == 0 && op != "" && op != "=" {
		return nil, false
	}
	switch op {
	case "", "=", "==":
		return ranges{{v, end}}, true
	case "!=":
		return ranges{{0, v}, {end, infinity}}, true
	case ">=":
		return ranges{{v, infinity}}, true
	case ">":
		return ranges{{end, infinity}}, true
	case "<":
		return ranges{{0, v}}, true
	case "<=":
		return ranges{{0, end}}, true
	case "~=":
		if n < 2 {
			return nil, false
		}
		return ranges{{v, (v/scale[n-1] + 1) * scale[n-1]}}, true
	case "~", "^":
		k := min(n, 2)
		if op == "^" {
			k = 1
			for k < n && v < scale[k] {
				k++
			}
		}
		return ranges{{v, (v/scale[k] + 1) * scale[k]}}, true
	}
	return nil, false
}

func parse(expr string, kind dialect) (ranges, bool) {
	if expr == "" || len(expr) > 128 || strings.ContainsAny(expr, "\r\n") {
		return nil, false
	}
	if kind == selector || kind == exact {
		return term(expr, kind)
	}
	expr = ws.ReplaceAllString(expr, "$1")
	alternatives := []string{expr}
	if kind == npmRange {
		alternatives = strings.Split(expr, "||")
	}
	var out ranges
	for _, alt := range alternatives {
		terms := strings.Fields(alt)
		if kind == pep440 {
			terms = strings.Split(alt, ",")
		}
		if len(terms) == 0 {
			return nil, false
		}
		if kind == npmRange && len(terms) == 3 && terms[1] == "-" {
			terms = []string{">=" + terms[0], "<=" + terms[2]}
		}
		group := ranges{{0, infinity}}
		for _, t := range terms {
			s, ok := term(strings.TrimSpace(t), kind)
			if !ok {
				return nil, false
			}
			group = group.intersect(s)
		}
		out = append(out, group...)
	}
	return out, true
}

type Rule struct {
	Source     string `json:"source"`
	Expression string `json:"expression,omitempty"`
	Issue      string `json:"issue,omitempty"`
	allowed    ranges
}
type Rules []Rule

func (r Rules) Evaluate(version string) string {
	if len(r) == 0 {
		return ""
	}
	allowed := ranges{{0, infinity}}
	for _, rule := range r {
		if rule.Issue != "" {
			return "UNKNOWN"
		}
		allowed = allowed.intersect(rule.allowed)
		if len(allowed) == 0 {
			return "CONFLICT"
		}
	}
	if version == "" {
		return "UNMEASURED"
	}
	v, n, wild, ok := number(version)
	if !ok || wild || n != 3 {
		return "UNKNOWN"
	}
	if allowed.includes(v) {
		return "PASS"
	}
	return "FAIL"
}
