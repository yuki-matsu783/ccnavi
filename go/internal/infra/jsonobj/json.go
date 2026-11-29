package jsonobj

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// Options は Dumps の引数。ゼロ値は 1 行（区切りは "," と ":"）。
type Options struct {
	// Indent は字下げの空白の数。0 は 1 行に出す。
	Indent int
	// SortKeys は Object のキーを昇順に並べ替えて出す（入れた順を使わない）。
	SortKeys bool
}

// MarshalJSON は入れた順にキーを書く。
func (o *Object) MarshalJSON() ([]byte, error) {
	return o.marshal(false)
}

func (o *Object) marshal(sorted bool) ([]byte, error) {
	if o == nil || len(o.keys) == 0 {
		return []byte("{}"), nil
	}
	keys := o.keys
	if sorted {
		keys = slices.Clone(keys)
		slices.Sort(keys)
	}
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, err := encode(k, false)
		if err != nil {
			return nil, err
		}
		b.Write(kb)
		b.WriteByte(':')
		vb, err := encode(o.vals[k], sorted)
		if err != nil {
			return nil, err
		}
		b.Write(vb)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// encode は HTML 用の逃がしなしで 1 つの値を書く。sorted のときは入れ子の Object も並べ替える。
func encode(v any, sorted bool) ([]byte, error) {
	if o, ok := v.(*Object); ok && sorted {
		return o.marshal(true)
	}
	// 空の列・表は null でなく [] と {} で出す。
	if rv := reflect.ValueOf(v); rv.IsValid() {
		switch rv.Kind() {
		case reflect.Slice:
			if rv.IsNil() && rv.Type().Elem().Kind() != reflect.Uint8 {
				return []byte("[]"), nil
			}
		case reflect.Map:
			if rv.IsNil() {
				return []byte("{}"), nil
			}
		}
	}
	if l, ok := v.([]any); ok {
		var b bytes.Buffer
		b.WriteByte('[')
		for i, item := range l {
			if i > 0 {
				b.WriteByte(',')
			}
			ib, err := encode(item, sorted)
			if err != nil {
				return nil, err
			}
			b.Write(ib)
		}
		b.WriteByte(']')
		return b.Bytes(), nil
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

// Dumps は v を JSON の文字列にする。v は encoding/json に渡せる値（*Object・[]any・map・struct など）。
func Dumps(v any, opts Options) (string, error) {
	raw, err := encode(v, opts.SortKeys)
	if err != nil {
		return "", err
	}
	if opts.Indent <= 0 {
		return string(raw), nil
	}
	var b bytes.Buffer
	if err := json.Indent(&b, raw, "", strings.Repeat(" ", opts.Indent)); err != nil {
		return "", err
	}
	return b.String(), nil
}

// Write は Dumps の文字列と改行を w に書く。
func Write(w io.Writer, v any, opts Options) error {
	text, err := Dumps(v, opts)
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, text+"\n")
	return err
}

// DecodeError は JSON として読めなかったこと。
type DecodeError struct{ err error }

func (e *DecodeError) Error() string { return e.err.Error() }
func (e *DecodeError) Unwrap() error { return e.err }

// Loads は JSON の文字列を読む。値は nil・bool・int・float64・string・[]any・*Object。
// 整数は int に収まれば int、収まらない整数は *big.Int、小数は float64。
func Loads(text string) (any, error) {
	if !json.Valid([]byte(text)) {
		var sink any
		err := json.Unmarshal([]byte(text), &sink)
		if err == nil {
			err = errors.New("invalid JSON")
		}
		return nil, &DecodeError{err}
	}
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	return readValue(dec)
}

func readValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, &DecodeError{err}
	}
	switch t := tok.(type) {
	case json.Delim:
		if t == '[' {
			items := []any{}
			for dec.More() {
				v, err := readValue(dec)
				if err != nil {
					return nil, err
				}
				items = append(items, v)
			}
			if _, err := dec.Token(); err != nil {
				return nil, &DecodeError{err}
			}
			return items, nil
		}
		obj := &Object{}
		for dec.More() {
			k, err := dec.Token()
			if err != nil {
				return nil, &DecodeError{err}
			}
			v, err := readValue(dec)
			if err != nil {
				return nil, err
			}
			obj.Set(k.(string), v)
		}
		if _, err := dec.Token(); err != nil {
			return nil, &DecodeError{err}
		}
		return obj, nil
	case json.Number:
		if n, err := strconv.Atoi(t.String()); err == nil {
			return n, nil
		}
		if !strings.ContainsAny(t.String(), ".eE") {
			n, _ := new(big.Int).SetString(t.String(), 10)
			return n, nil
		}
		f, err := strconv.ParseFloat(t.String(), 64)
		if err != nil {
			return nil, &DecodeError{fmt.Errorf("number %s: %w", t, err)}
		}
		return f, nil
	}
	return tok, nil
}
