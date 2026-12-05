package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
)

// Kind tells which JSON type a parameter value has.
type Kind int

const (
	KindNumber Kind = iota
	KindString
	KindOther // bool, null, array or object
)

// Value is one parameter value. It keeps the int/float difference of the
// JSON literal, because messages and the preset file print 20 and 20.0 differently.
type Value struct {
	Kind  Kind
	Num   float64
	Float bool   // the literal had a '.', 'e' or 'E'
	Lit   string // int literal or string contents
}

// Field is one key and value, in file order.
type Field struct {
	Key string
	Val Value
}

// Params is an ordered parameter set. Order matters for CPL001 findings.
type Params []Field

// Get returns the value of a key.
func (p Params) Get(key string) (Value, bool) {
	for _, f := range p {
		if f.Key == key {
			return f.Val, true
		}
	}
	return Value{}, false
}

// num returns the number of a key. Call it only on a validated set.
func (p Params) num(key string) float64 {
	v, _ := p.Get(key)
	return v.Num
}

// with returns a copy of p with one value replaced (or added at the end).
func (p Params) with(key string, v Value) Params {
	out := append(Params(nil), p...)
	for i := range out {
		if out[i].Key == key {
			out[i].Val = v
			return out
		}
	}
	return append(out, Field{key, v})
}

// IsNum is true for a finite JSON number.
func (v Value) IsNum() bool {
	return v.Kind == KindNumber && !math.IsInf(v.Num, 0) && !math.IsNaN(v.Num)
}

// String prints the value as Python str() does.
func (v Value) String() string {
	switch {
	case v.Kind == KindNumber && v.Float:
		return pyRepr(v.Num)
	case v.Kind == KindNumber && v.Lit == "-0":
		return "0"
	default:
		return v.Lit
	}
}

func intVal(i int) Value { return Value{Kind: KindNumber, Num: float64(i), Lit: strconv.Itoa(i)} }

func floatVal(f float64) Value { return Value{Kind: KindNumber, Num: f, Float: true} }

func strVal(s string) Value { return Value{Kind: KindString, Lit: s} }

var (
	errNotJSON   = errors.New("not valid JSON")
	errNotObject = errors.New("file must hold a JSON object")
)

// ParseParams reads a JSON object and keeps the key order.
// A repeated key keeps its first position and takes its last value, as in Python.
func ParseParams(data []byte) (Params, error) {
	if !json.Valid(data) {
		return nil, errNotJSON
	}
	trim := bytes.TrimLeft(data, " \t\r\n")
	if len(trim) == 0 || trim[0] != '{' {
		return nil, errNotObject
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if _, err := dec.Token(); err != nil { // the opening brace
		return nil, err
	}
	var p Params
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := tok.(string)
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		v, err := toValue(raw)
		if err != nil {
			return nil, err
		}
		if _, ok := p.Get(key); ok {
			p = p.with(key, v)
		} else {
			p = append(p, Field{key, v})
		}
	}
	if _, err := dec.Token(); err != nil && err != io.EOF { // the closing brace
		return nil, err
	}
	return p, nil
}

func toValue(raw json.RawMessage) (Value, error) {
	s := strings.TrimSpace(string(raw))
	switch s[0] {
	case '"':
		var str string
		err := json.Unmarshal(raw, &str)
		return strVal(str), err
	case 't', 'f', 'n', '[', '{':
		return Value{Kind: KindOther, Lit: s}, nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return Value{}, err
	}
	// Python reads 1e400 as inf (not a number by the checks). ParseFloat gives inf too.
	return Value{Kind: KindNumber, Num: f, Float: strings.ContainsAny(s, ".eE"), Lit: s}, nil
}
