package search

import "testing"

func TestProseCopies(t *testing.T) {
	if BodyKey("a\n\nb ") != BodyKey("a\r\nb") {
		t.Fatal("blank line")
	}
	if BodyKey("~~~\na\n\nb\n~~~") == BodyKey("~~~\na\nb\n~~~") {
		t.Fatal("changed code")
	}
	if BodyKey("limit 1") == BodyKey("limit 2") {
		t.Fatal("changed value")
	}
}
