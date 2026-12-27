package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/say"
)

// What a call brings and what it gets back, as JSON.

func writeJSON(w http.ResponseWriter, status int, v any) {
	encode(w, status, say.Answer(saidIn(w, saysIn(w)), v))
}

func encode(w http.ResponseWriter, status int, v any) {
	var body bytes.Buffer
	_ = json.NewEncoder(&body).Encode(v)
	w.Header().Set("Content-Type", "application/json")
	// It tells compress that the first piece is all of it.
	w.Header().Set("Content-Length", strconv.Itoa(body.Len()))
	w.WriteHeader(status)
	_, _ = w.Write(body.Bytes())
}

// readJSON decodes a request body strictly: unknown fields are an error, so
// nobody can slip an approval into a request. An action called without a
// body reads it as {}, so its own checks say what is missing; a PUT or PATCH
// sets what its body says and needs one.
func readJSON(r *http.Request, v any) error { return readJSONUpTo(r, v, 1<<20) }

// readJSONUpTo is readJSON for a body of at most limit bytes.
func readJSONUpTo(r *http.Request, v any, limit int64) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, limit))
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	if errors.Is(err, io.EOF) && r.Method != http.MethodPut && r.Method != http.MethodPatch {
		return nil
	}
	return bodyError(err, v)
}

// bodyError says in plain words why a request body does not decode into v;
// nil for no error.
func bodyError(err error, v any) error {
	if err == nil {
		return nil
	}
	e := &Error{Status: http.StatusBadRequest, Msg: "The request body does not fit this call", Raw: err.Error()}
	var typ *json.UnmarshalTypeError
	var syn *json.SyntaxError
	switch field, unknown := strings.CutPrefix(err.Error(), "json: unknown field "); {
	case errors.Is(err, io.EOF):
		e.Msg, e.Detail, e.Raw = "This call needs a JSON body", takes(v), ""
	case unknown:
		e.Detail = "It has the field " + field + ", which this call does not take."
	case errors.As(err, &typ):
		e.Detail = fmt.Sprintf("The field %q holds a %s, which does not fit it.", typ.Field, typ.Value)
	case errors.As(err, &syn):
		e.Detail = "It is not valid JSON."
	}
	return e
}

// takes names the fields a body of v's type has, as a sentence; "" for a
// body that is not a struct.
func takes(v any) string {
	t := reflect.TypeOf(v)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return ""
	}
	var names []string
	for i := range t.NumField() {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if !f.IsExported() || name == "-" {
			continue
		}
		if name == "" {
			name = f.Name
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		return ""
	}
	return "It takes " + cell.AndList(names) + "."
}
