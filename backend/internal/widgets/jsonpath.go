package widgets

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// DecodeJSONNumber decodes raw JSON bytes using json.Number so large integers
// and decimal values preserve precision during path extraction.
func DecodeJSONNumber(raw []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("decode json: %w", err)
	}
	return doc, nil
}

// ExtractPath evaluates a simplified JSONPath / gjson-compatible expression
// against doc. Supported syntax:
//   - optional leading "$" or "$."
//   - dotted object keys: a.b.c (escape literal dots with \.)
//   - bracket string keys: ["a.b"] or ['a.b']
//   - numeric array indices: items[0].name, items.0.name, items[-1]
//   - array/object length: #, items.#, $.items.#, or .length fallback when key absent
//   - gjson filters: items.#(key==val).field, items.#(key!=val).field
//   - JSONPath filters: items[?(@.key=='val')].field, items[?(@.key!="val")].field
func ExtractPath(doc any, expr string) (any, bool) {
	trimmed := strings.TrimSpace(expr)
	if trimmed == "" || trimmed == "$" {
		return doc, true
	}
	if strings.HasPrefix(trimmed, "$.") {
		trimmed = trimmed[2:]
	} else if strings.HasPrefix(trimmed, "$[") {
		trimmed = trimmed[1:]
	}

	tokens, err := tokenizePath(trimmed)
	if err != nil || len(tokens) == 0 {
		return nil, false
	}
	return evalTokens(doc, tokens)
}

// ExtractString evaluates expr against doc and formats the matched value as a string.
func ExtractString(doc any, expr string) (string, bool) {
	val, ok := ExtractPath(doc, expr)
	if !ok || val == nil {
		return "", false
	}
	switch v := val.(type) {
	case string:
		return v, true
	case json.Number:
		return v.String(), true
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return "", false
		}
		return strconv.FormatFloat(v, 'f', -1, 64), true
	case int:
		return strconv.Itoa(v), true
	case int64:
		return strconv.FormatInt(v, 10), true
	case bool:
		return strconv.FormatBool(v), true
	default:
		return "", false
	}
}

// ExtractFloat64 evaluates expr against doc and parses a finite float64 value if possible.
func ExtractFloat64(doc any, expr string) (float64, bool) {
	val, ok := ExtractPath(doc, expr)
	if !ok || val == nil {
		return 0, false
	}
	return asFiniteFloat64(val)
}

// ExtractObjectSlice evaluates expr against doc and returns the matched array items
// as a slice of JSON objects (skipping non-object elements).
func ExtractObjectSlice(doc any, expr string) ([]map[string]any, bool) {
	val, ok := ExtractPath(doc, expr)
	if !ok || val == nil {
		return nil, false
	}
	arr, ok := val.([]any)
	if !ok {
		return nil, false
	}
	out := make([]map[string]any, 0, len(arr))
	for _, elem := range arr {
		if m, isObj := elem.(map[string]any); isObj {
			out = append(out, m)
		}
	}
	return out, true
}

func asFiniteFloat64(val any) (float64, bool) {
	switch v := val.(type) {
	case json.Number:
		f, err := v.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, false
		}
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return 0, false
		}
		f, err := strconv.ParseFloat(trimmed, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	default:
		return 0, false
	}
}

type tokenKind int

const (
	tokenKey tokenKind = iota
	tokenIndex
	tokenLength
	tokenFilter
)

type pathToken struct {
	kind      tokenKind
	key       string
	index     int
	filterKey string
	filterOp  string
	filterVal string
	matchAll  bool
}

func tokenizePath(expr string) ([]pathToken, error) {
	var tokens []pathToken
	i := 0
	n := len(expr)

	for i < n {
		if expr[i] == '.' {
			i++
			continue
		}

		// gjson length or filter: # or #(key==val) or #(key==val)#
		if expr[i] == '#' {
			if i+1 < n && expr[i+1] == '(' {
				end := findMatchingParen(expr, i+1)
				if end < 0 {
					return nil, fmt.Errorf("unterminated filter")
				}
				cond := expr[i+2 : end]
				ft, err := parseFilterCondition(cond)
				if err != nil {
					return nil, err
				}
				i = end + 1
				if i < n && expr[i] == '#' {
					ft.matchAll = true
					i++
				}
				tokens = append(tokens, ft)
				continue
			}
			// Ensure standalone # token
			if i+1 == n || expr[i+1] == '.' || expr[i+1] == '[' {
				tokens = append(tokens, pathToken{kind: tokenLength})
				i++
				continue
			}
		}

		// Bracket notation: [0], [-1], ["a.b"], ['a.b'], [?(@.k=='v')]
		if expr[i] == '[' {
			end := findClosingBracket(expr, i)
			if end < 0 {
				return nil, fmt.Errorf("unterminated bracket")
			}
			inner := strings.TrimSpace(expr[i+1 : end])
			i = end + 1
			if inner == "" {
				return nil, fmt.Errorf("empty bracket")
			}
			if strings.HasPrefix(inner, "?(") && strings.HasSuffix(inner, ")") {
				cond := strings.TrimSpace(inner[2 : len(inner)-1])
				cond = strings.TrimPrefix(cond, "@.")
				cond = strings.TrimPrefix(cond, "@")
				ft, err := parseFilterCondition(cond)
				if err != nil {
					return nil, err
				}
				tokens = append(tokens, ft)
				continue
			}
			if (strings.HasPrefix(inner, "\"") && strings.HasSuffix(inner, "\"")) ||
				(strings.HasPrefix(inner, "'") && strings.HasSuffix(inner, "'")) {
				key := inner[1 : len(inner)-1]
				tokens = append(tokens, pathToken{kind: tokenKey, key: key})
				continue
			}
			idx, err := strconv.Atoi(inner)
			if err != nil {
				return nil, fmt.Errorf("invalid array index %q", inner)
			}
			tokens = append(tokens, pathToken{kind: tokenIndex, index: idx})
			continue
		}

		// Dotted key or plain numeric index (gjson supports items.0.name)
		var buf strings.Builder
		escaped := false
		for i < n {
			ch := expr[i]
			if escaped {
				buf.WriteByte(ch)
				escaped = false
				i++
				continue
			}
			if ch == '\\' {
				escaped = true
				i++
				continue
			}
			if ch == '.' || ch == '[' {
				break
			}
			buf.WriteByte(ch)
			i++
		}
		if escaped {
			buf.WriteByte('\\')
		}
		seg := buf.String()
		if seg == "" {
			continue
		}
		tokens = append(tokens, pathToken{kind: tokenKey, key: seg})
	}

	return tokens, nil
}

func findMatchingParen(s string, openIdx int) int {
	depth := 0
	var quote byte
	for i := openIdx; i < len(s); i++ {
		ch := s[i]
		if quote != 0 {
			if ch == '\\' {
				i++
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quote = ch
			continue
		}
		switch ch {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func findClosingBracket(s string, openIdx int) int {
	depth := 0
	var quote byte
	for i := openIdx; i < len(s); i++ {
		ch := s[i]
		if quote != 0 {
			if ch == '\\' {
				i++
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quote = ch
			continue
		}
		switch ch {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func parseFilterCondition(cond string) (pathToken, error) {
	cond = strings.TrimSpace(cond)
	for _, op := range []string{"==", "!=", "="} {
		if idx := strings.Index(cond, op); idx > 0 {
			left := strings.TrimSpace(cond[:idx])
			right := strings.TrimSpace(cond[idx+len(op):])
			if (strings.HasPrefix(right, "\"") && strings.HasSuffix(right, "\"")) ||
				(strings.HasPrefix(right, "'") && strings.HasSuffix(right, "'")) {
				right = right[1 : len(right)-1]
			}
			if op == "=" {
				op = "=="
			}
			return pathToken{
				kind:      tokenFilter,
				filterKey: left,
				filterOp:  op,
				filterVal: right,
			}, nil
		}
	}
	return pathToken{}, fmt.Errorf("unsupported filter expression %q", cond)
}

func evalTokens(cur any, tokens []pathToken) (any, bool) {
	if len(tokens) == 0 {
		return cur, true
	}
	tok := tokens[0]
	rest := tokens[1:]

	switch tok.kind {
	case tokenLength:
		switch v := cur.(type) {
		case []any:
			if len(rest) == 0 {
				return len(v), true
			}
			return nil, false
		case map[string]any:
			if len(rest) == 0 {
				return len(v), true
			}
			return nil, false
		default:
			return nil, false
		}

	case tokenIndex:
		arr, ok := cur.([]any)
		if !ok {
			return nil, false
		}
		idx := tok.index
		if idx < 0 {
			idx = len(arr) + idx
		}
		if idx < 0 || idx >= len(arr) {
			return nil, false
		}
		return evalTokens(arr[idx], rest)

	case tokenFilter:
		arr, ok := cur.([]any)
		if !ok {
			return nil, false
		}
		if tok.matchAll {
			var matched []any
			for _, elem := range arr {
				if matchesFilter(elem, tok) {
					if len(rest) == 0 {
						matched = append(matched, elem)
					} else if v, found := evalTokens(elem, rest); found {
						matched = append(matched, v)
					}
				}
			}
			if len(matched) == 0 {
				return nil, false
			}
			return matched, true
		}
		for _, elem := range arr {
			if matchesFilter(elem, tok) {
				return evalTokens(elem, rest)
			}
		}
		return nil, false

	case tokenKey:
		switch v := cur.(type) {
		case map[string]any:
			if next, ok := v[tok.key]; ok {
				return evalTokens(next, rest)
			}
			if tok.key == "length" && len(rest) == 0 {
				return len(v), true
			}
			return nil, false
		case []any:
			if idx, err := strconv.Atoi(tok.key); err == nil {
				if idx < 0 {
					idx = len(v) + idx
				}
				if idx >= 0 && idx < len(v) {
					return evalTokens(v[idx], rest)
				}
				return nil, false
			}
			if tok.key == "length" && len(rest) == 0 {
				return len(v), true
			}
			// Handle gjson array projection when next token is key? Only if not numeric.
			return nil, false
		default:
			return nil, false
		}

	default:
		return nil, false
	}
}

func matchesFilter(elem any, tok pathToken) bool {
	val, ok := ExtractPath(elem, tok.filterKey)
	if !ok {
		return tok.filterOp == "!="
	}
	var str string
	switch v := val.(type) {
	case string:
		str = v
	case json.Number:
		str = v.String()
	case bool:
		str = strconv.FormatBool(v)
	default:
		str = fmt.Sprint(v)
	}
	if tok.filterOp == "!=" {
		return str != tok.filterVal
	}
	return str == tok.filterVal
}
