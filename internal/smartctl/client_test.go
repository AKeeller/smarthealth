package smartctl

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestScanRead(t *testing.T) {
	c := Client{time.Second, func(_ context.Context, a ...string) ([]byte, int, error) {
		switch strings.Join(a, " ") {
		case "--scan-open -j":
			return []byte(`{"devices":[{"name":"/dev/sda","type":"sntrealtek"},{"name":"/dev/sdb","type":"sat"}]}`), 0, nil
		case "-a -j -d sntrealtek /dev/sda", "-a -j -d sat /dev/sdb":
			return []byte(`{"smart_status":{"passed":false}}`), 72, nil
		default:
			t.Fatal(a)
			return nil, 0, nil
		}
	}}
	ds, err := c.Scan(t.Context())
	if err != nil || len(ds) != 2 {
		t.Fatal(ds, err)
	}
	for _, d := range ds {
		r := c.Read(t.Context(), d)
		if r.Exit != 72 || r.Err != nil || r.Data == nil {
			t.Fatal(r)
		}
	}
}
func TestErrors(t *testing.T) {
	for _, raw := range []string{"", "null", "[]", "{}", "{", "{}{}"} {
		if _, err := Decode([]byte(raw)); err == nil {
			t.Error(raw)
		}
	}
	c := Client{time.Second, func(context.Context, ...string) ([]byte, int, error) { return []byte(`{"devices":[]}`), 0, nil }}
	if _, err := c.Scan(t.Context()); err == nil {
		t.Fatal("empty scan")
	}
	c.Run = func(ctx context.Context, _ ...string) ([]byte, int, error) { <-ctx.Done(); return nil, 0, nil }
	c.Timeout = time.Millisecond
	if _, err := c.Scan(t.Context()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}
