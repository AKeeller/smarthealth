// Package smartctl reads smartctl JSON, retaining absent fields and exact counters.
package smartctl

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strconv"
)

type Object map[string]any

func Decode(data []byte) (Object, error) {
	return decode(bytes.NewReader(data))
}

func decode(r io.Reader) (Object, error) {
	d := json.NewDecoder(r)
	d.UseNumber()
	var o Object
	if d.Decode(&o) != nil || len(o) == 0 || d.Decode(new(any)) != io.EOF {
		return nil, errors.New("invalid or empty smartctl JSON")
	}
	return o, nil
}
func (o Object) Child(key string) Object {
	v, _ := o[key].(map[string]any)
	return v
}
func (o Object) Rows(key string) []Object {
	a, _ := o[key].([]any)
	if len(a) == 0 {
		return nil
	}
	out := make([]Object, 0, len(a))
	for _, item := range a {
		if v, ok := item.(map[string]any); ok {
			out = append(out, v)
		}
	}
	return out
}
func (o Object) Text(key string) string { s, _ := o[key].(string); return s }
func (o Object) Int(key string) (int64, bool) {
	n, ok := o[key].(json.Number)
	if !ok {
		return 0, false
	}
	i, err := strconv.ParseInt(n.String(), 10, 64)
	return i, err == nil
}
