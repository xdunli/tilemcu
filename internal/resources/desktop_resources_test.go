package resources

import (
	"bytes"
	"compress/gzip"
	"testing"
)

func TestGunzipDesktopResourceExact(t *testing.T) {
	payloads := [][]byte{
		[]byte(""),
		[]byte("hello"),
		bytes.Repeat([]byte("TileMCU 资源数据 0123456789\n"), 1000),
	}
	for _, want := range payloads {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		if _, err := zw.Write(want); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		got, err := gunzipDesktopResource(buf.Bytes())
		if err != nil {
			t.Fatalf("gunzip failed: %v", err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("gunzip mismatch: got %d bytes want %d", len(got), len(want))
		}
	}
}
