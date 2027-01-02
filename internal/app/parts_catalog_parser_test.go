package app

import (
	"encoding/csv"
	"io"
	"reflect"
	"strings"
	"testing"
)

func TestParseGapPartsRecordsMatchesCSV(t *testing.T) {
	raw := "name\tdesc\tnote\r\n" +
		"A\tplain text\tok\n" +
		"B\t\"quoted\ttab\"\t\"say \"\"hi\"\"\"\n" +
		"\n" +
		"C\t\"line one\nline two\"\tlast\n" +
		"D\t\t\n"
	want := [][]string{}
	r := csv.NewReader(strings.NewReader(raw))
	r.Comma = '\t'
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("csv reference parse failed: %v", err)
		}
		want = append(want, rec)
	}
	got := [][]string{}
	parseGapPartsRecords(raw, func(rec []string) {
		got = append(got, append([]string(nil), rec...))
	})
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parse mismatch:\n got %q\nwant %q", got, want)
	}
}
