package jsonobj

import "testing"

func TestDumpsKeepsOrderAndUTF8(t *testing.T) {
	o := NewObject("b", []any{1, 1.5, true, nil, "é<&>\n"}, "a", &Object{}, "c", NewObject("z", 1, "y", []any{}))
	got, err := Dumps(o, Options{})
	want := `{"b":[1,1.5,true,null,"é<&>\n"],"a":{},"c":{"z":1,"y":[]}}`
	if err != nil || got != want {
		t.Errorf("got %q %v\nwant %q", got, err, want)
	}
	got, _ = Dumps(o, Options{SortKeys: true})
	if want := `{"a":{},"b":[1,1.5,true,null,"é<&>\n"],"c":{"y":[],"z":1}}`; got != want {
		t.Errorf("sorted %q", got)
	}
	got, _ = Dumps(NewObject("a", []any{1}), Options{Indent: 2})
	if want := "{\n  \"a\": [\n    1\n  ]\n}"; got != want {
		t.Errorf("indent %q", got)
	}
}

func TestLoadsKeepsOrderAndIntFloat(t *testing.T) {
	v, err := Loads(`{"b": 1, "a": [2.0, 3, "x"], "b": 4}`)
	o, _ := v.(*Object)
	if err != nil || o == nil {
		t.Fatalf("%v", err)
	}
	if k := o.Keys(); len(k) != 2 || k[0] != "b" || k[1] != "a" || o.Value("b") != 4 {
		t.Errorf("keys %v", k)
	}
	l := o.Value("a").([]any)
	if l[0] != 2.0 || l[1] != 3 {
		t.Errorf("numbers %#v", l)
	}
}

func TestLoadsRefusals(t *testing.T) {
	for _, in := range []string{"", "{", "[1,]", "NaN", `{"a":1} x`} {
		if _, err := Loads(in); err == nil {
			t.Errorf("%q は読めない", in)
		} else if _, ok := err.(*DecodeError); !ok {
			t.Errorf("%q: %T", in, err)
		}
	}
}
