package say

import (
	"reflect"
	"strings"
	"sync"
)

// Tag marks a field of an answer whose text is the platform's: `said:"platform"`
// if all of it is, `said:"mixed"` if people, agents or apps write there too.
// `said:"platform,Ours"` is the platform's only where the value's field Ours, a
// bool, is true: a title that is a name, or somebody's own words, in others.
// A field without the mark is never changed.
const Tag = "said"

// Answer is a value with the texts its types mark said in a language. The
// value itself stays as it is; what does not change is shared with it.
func Answer(lang string, v any) any {
	if v == nil || tableOf(lang) == nil {
		return v
	}
	if out, changed := (answering{lang}).value(reflect.ValueOf(v), ""); changed {
		return out.Interface()
	}
	return v
}

type answering struct{ lang string }

func (a answering) value(v reflect.Value, mark string) (reflect.Value, bool) {
	switch v.Kind() {
	case reflect.String:
		return a.text(v, mark)
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() || v.Kind() == reflect.Pointer && !speaks(v.Type().Elem(), mark) {
			return v, false
		}
		e, changed := a.value(v.Elem(), mark)
		if !changed {
			return v, false
		}
		if v.Kind() == reflect.Interface {
			out := reflect.New(v.Type()).Elem()
			out.Set(e)
			return out, true
		}
		out := reflect.New(v.Type().Elem())
		out.Elem().Set(e)
		return out, true
	case reflect.Struct:
		out, copied := v, false
		for _, f := range planOf(v.Type()) {
			if f.when != nil && !v.FieldByIndex(f.when).Bool() {
				continue
			}
			e, changed := a.value(v.FieldByIndex(f.at), f.mark)
			if !changed {
				continue
			}
			if !copied {
				out, copied = reflect.New(v.Type()).Elem(), true
				out.Set(v)
			}
			out.FieldByIndex(f.at).Set(e)
		}
		return out, copied
	case reflect.Slice, reflect.Array:
		if !speaks(v.Type().Elem(), mark) {
			return v, false
		}
		out, copied := v, false
		for i := range v.Len() {
			e, changed := a.value(v.Index(i), mark)
			if !changed {
				continue
			}
			if !copied {
				out, copied = reflect.New(v.Type()).Elem(), true
				if v.Kind() == reflect.Slice {
					out.Set(reflect.MakeSlice(v.Type(), v.Len(), v.Len()))
				}
				reflect.Copy(out, v)
			}
			out.Index(i).Set(e)
		}
		return out, copied
	case reflect.Map:
		if v.IsNil() || !speaks(v.Type().Elem(), mark) {
			return v, false
		}
		out, copied := v, false
		for k, x := range v.Seq2() {
			e, changed := a.value(x, mark)
			if !changed {
				continue
			}
			if !copied {
				out, copied = reflect.MakeMapWithSize(v.Type(), v.Len()), true
				for k, x := range v.Seq2() {
					out.SetMapIndex(k, x)
				}
			}
			out.SetMapIndex(k, e)
		}
		return out, copied
	}
	return v, false
}

func (a answering) text(v reflect.Value, mark string) (reflect.Value, bool) {
	was, is := v.String(), ""
	switch mark {
	case "platform":
		is = In(a.lang, was)
	case "mixed":
		is = Whole(a.lang, was)
	default:
		return v, false
	}
	if is == was {
		return v, false
	}
	out := reflect.New(v.Type()).Elem()
	out.SetString(is)
	return out, true
}

// field is one of a struct that leads to marked texts, when the one that says
// whether they are the platform's this time.
type field struct {
	at, when []int
	mark     string
}

// plans hold the fields of each type, spoken whether a type leads to any.
var plans, spoken sync.Map

func planOf(t reflect.Type) []field {
	if p, ok := plans.Load(t); ok {
		return p.([]field)
	}
	var out []field
	for _, f := range reflect.VisibleFields(t) {
		// What an embedded struct has comes up by itself.
		if !f.IsExported() || f.Anonymous && f.Type.Kind() == reflect.Struct || behindPointer(t, f.Index) {
			continue
		}
		mark, when, _ := strings.Cut(f.Tag.Get(Tag), ",")
		if !speaks(f.Type, mark) {
			continue
		}
		x := field{at: f.Index, mark: mark}
		if when != "" {
			ours, ok := t.FieldByName(when)
			if !ok || ours.Type.Kind() != reflect.Bool {
				panic(t.String() + " has no bool " + when + ", which its field " + f.Name + " names")
			}
			x.when = ours.Index
		}
		out = append(out, x)
	}
	plans.Store(t, out)
	return out
}

// behindPointer tells of a field an embedded pointer leads to, which the
// pointer itself brings.
func behindPointer(t reflect.Type, at []int) bool {
	for _, i := range at[:len(at)-1] {
		if t = t.Field(i).Type; t.Kind() == reflect.Pointer {
			return true
		}
	}
	return false
}

// speaks tells whether values of a type can hold marked texts.
func speaks(t reflect.Type, mark string) bool {
	switch t.Kind() {
	case reflect.String:
		return mark != ""
	case reflect.Interface:
		return true
	case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
		return speaks(t.Elem(), mark)
	case reflect.Struct:
		if s, ok := spoken.Load(t); ok {
			return s.(bool)
		}
		// A type that holds itself is asked about while it is looked at.
		spoken.Store(t, true)
		s := len(planOf(t)) > 0
		spoken.Store(t, s)
		return s
	}
	return false
}
