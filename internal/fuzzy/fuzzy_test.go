package fuzzy

import "testing"

func TestScore(t *testing.T) {
	if Score("open", "打开实例 web", "", "open machine") != 2 {
		t.Fatal("keyword score")
	}
	if Score("web", "web console", "", "") != 0 {
		t.Fatal("prefix score")
	}
	if Score("xyz", "web", "", "") != -1 {
		t.Fatal("no match")
	}
	if !Subsequence("abc", "aXbXc") || Subsequence("acb", "abc") {
		t.Fatal("subsequence")
	}
}
