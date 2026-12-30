package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestReadChanges(t *testing.T) {
	got, err := readChanges(strings.NewReader("# id\tlanguage\n12\ten\tA Title\n\n34\tko\n"))
	if err != nil || !reflect.DeepEqual(got, []change{{12, "en"}, {34, "ko"}}) {
		t.Fatalf("got %v err %v", got, err)
	}
	for _, bad := range []string{"12\n", "x\ten\n", "12\tenglish\n", "12\ten\n12\tko\n"} {
		if _, err := readChanges(strings.NewReader(bad)); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
}
