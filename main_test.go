// Copyright 2026 Tamás Gulácsi.
//
// SPDX-License-Identifier: AGPL-3.0

package main

import "testing"

func TestDiff(t *testing.T) {
	a := []Package{{Name: "a", Version: "1", DrvPath: "x"}, {Name: "b", Version: "1", DrvPath: "y"}, {Name: "c", Version: "1", DrvPath: "z"}}
	b := []Package{{Name: "a", Version: "2", DrvPath: "xx"}, {Name: "b", Version: "1", DrvPath: "yy"}, {Name: "d", Version: "1", DrvPath: "zz"}}
	got := diff(a, b)
	want := []string{"version", "derivation", "removed", "added"}
	if len(got) != len(want) {
		t.Fatal(got)
	}
	for i, k := range want {
		if got[i].Kind != k {
			t.Fatal(got)
		}
	}
}
func TestDuplicates(t *testing.T) {
	p := Package{Name: "a", Version: "1", DrvPath: "x"}
	if len(diff([]Package{p, p}, []Package{p})) != 0 {
		t.Fatal("duplicate change")
	}
}
