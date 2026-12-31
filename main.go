// Copyright 2026 Tamás Gulácsi.
//
// SPDX-License-Identifier: AGPL-3.0

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"maps"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	// "github.com/hashicorp/go-version"
)

type Package struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	DrvPath string `json:"drvPath"`
}
type Change struct {
	Kind string    `json:"kind"`
	Name string    `json:"name"`
	Old  []Package `json:"old,omitempty"`
	New  []Package `json:"new,omitempty"`
}

func comparePackages(a, b Package) int { return strings.Compare(a.Version, b.Version) }

func nix(ctx context.Context, args ...string) ([]byte, error) {
	args = append([]string{"--extra-experimental-features", "nix-command flakes"}, args...)
	c := exec.CommandContext(ctx, "nix", args...)
	c.Stderr = os.Stderr
	b, e := c.Output()
	if e != nil {
		return nil, fmt.Errorf("nix %s: %w", strings.Join(args, " "), e)
	}
	return b, nil
}

const apply = `c: let packages = c.environment.systemPackages ++
	builtins.concatLists (builtins.map (u: u.packages) (builtins.attrValues c.users.users)) ++
	[ c.boot.kernelPackages.kernel c.systemd.package ]; in
	builtins.map (p: {
		name = p.pname or (builtins.parseDrvName p.name).name;
		version = p.version or (builtins.parseDrvName p.name).version;
		drvPath = p.drvPath;
	}) packages`

func snapshot(ctx context.Context, flake, host, lock string) ([]Package, error) {
	attr := flake + "#nixosConfigurations." + stringQuote(host) + ".config"
	args := []string{"eval", "--json", "--no-update-lock-file", "--no-write-lock-file", "--apply", apply, attr}
	if lock != "" {
		args = append(args, "--reference-lock-file", lock)
	}
	b, e := nix(ctx, args...)
	if e != nil {
		return nil, e
	}
	var p []Package
	e = json.Unmarshal(b, &p)
	return p, e
}
func stringQuote(s string) string { b, _ := json.Marshal(s); return string(b) }
func group(ps []Package) map[string][]Package {
	m := map[string][]Package{}
	seen := map[Package]bool{}
	for _, p := range ps {
		if !seen[p] {
			m[p.Name] = append(m[p.Name], p)
			seen[p] = true
		}
	}
	for _, v := range m {
		slices.SortFunc(v, comparePackages)
	}
	return m
}

func diff(old, new []Package) []Change {
	a, b := group(old), group(new)
	names := make(map[string]struct{}, len(old)+len(new))
	for n := range a {
		names[n] = struct{}{}
	}
	for n := range b {
		names[n] = struct{}{}
	}
	out := make([]Change, 0, len(names))
	for _, n := range slices.Sorted(maps.Keys(names)) {
		x, y := a[n], b[n]
		kind := ""
		switch {
		case len(x) == 0:
			kind = "added"
		case len(y) == 0:
			kind = "removed"
		default:
			if versions(x) != versions(y) {
				kind = "version"
			} else if !equal(x, y) {
				kind = "derivation"
			}
		}
		if kind != "" {
			out = append(out, Change{Kind: kind, Name: n, Old: x, New: y})
		}
	}
	return out
}

func versions(ps []Package) string {
	if !slices.IsSortedFunc(ps, comparePackages) {
		log.Printf("WARN: ps is not sorted!")
		slices.SortFunc(ps, comparePackages)
	}
	var last string
	var buf strings.Builder
	v := make([]string, len(ps))
	for _, p := range ps {
		if len(v) == 0 || last != p.Version {
			last = p.Version
			if len(v) != 0 {
				buf.WriteString(", ")
			}
			buf.WriteString(p.Version)
		}
	}
	return buf.String()
}

func equal(a, b []Package) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func run(ctx context.Context) error {
	flake := flag.String("flake", ".", "local flake directory")
	host := flag.String("host", "", "NixOS configuration name (default: hostname)")
	inputs := flag.String("inputs", "", "comma-separated inputs to update; default: all")
	asJSON := flag.Bool("json", false, "JSON report")
	all := flag.Bool("rebuilds", false, "include same-version derivation changes in text report")
	flag.Parse()
	if *host == "" {
		h, e := os.Hostname()
		if e != nil {
			return e
		}
		*host = h
	}
	dir, e := filepath.Abs(*flake)
	if e != nil {
		return e
	}
	original := filepath.Join(dir, "flake.lock")
	data, e := os.ReadFile(original)
	if e != nil {
		return fmt.Errorf("existing flake.lock required: %w", e)
	}
	tmp, e := os.MkdirTemp("", "nixos-impact-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	oldLock := filepath.Join(tmp, "old.lock")
	newLock := filepath.Join(tmp, "new.lock")
	if e = os.WriteFile(oldLock, data, 0600); e != nil {
		return e
	}
	fmt.Fprintln(os.Stderr, "Evaluating current configuration...")
	old, e := snapshot(ctx, dir, *host, oldLock)
	if e != nil {
		return e
	}
	fmt.Fprintln(os.Stderr, "Resolving updated inputs...")
	args := []string{"flake", "update", "--flake", dir, "--reference-lock-file", oldLock, "--output-lock-file", newLock}
	if *inputs != "" {
		for i := range strings.SplitSeq(*inputs, ",") {
			i = strings.TrimSpace(i)
			if i == "" || strings.HasPrefix(i, "-") {
				return fmt.Errorf("invalid input: %q", i)
			}
			args = append(args, i)
		}
	}
	if _, e = nix(ctx, args...); e != nil {
		return e
	}
	if _, e = os.Stat(newLock); os.IsNotExist(e) {
		return fmt.Errorf("nix did not produce alternate lock file")
	}
	if e != nil {
		return e
	}
	fmt.Fprintln(os.Stderr, "Evaluating updated configuration...")
	new, e := snapshot(ctx, dir, *host, newLock)
	if e != nil {
		return e
	}
	after, e := os.ReadFile(original)
	if e != nil {
		return e
	}
	if string(data) != string(after) {
		return fmt.Errorf("original lock file changed during analysis")
	}
	changes := diff(old, new)
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(changes)
	}
	counts := map[string]int{}
	for _, c := range changes {
		counts[c.Kind]++
		if c.Kind == "derivation" && !*all {
			continue
		}
		fmt.Printf("%-12s %-35s %s -> %s\n", c.Kind, c.Name, versions(c.Old), versions(c.New))
	}
	fmt.Printf("\nAdded: %d | Removed: %d | Version changes: %d | Same-version derivation changes: %d\n", counts["added"], counts["removed"], counts["version"], counts["derivation"])
	return nil
}
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if e := run(ctx); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
