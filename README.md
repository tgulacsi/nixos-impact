# nixos-impact

Go 1.22+, modern Nix with flakes and alternate lock file flags (target: Nix 2.32+).

```
go build .
./nixos-impact -flake /etc/nixos -host myhost
./nixos-impact -flake /etc/nixos -host myhost -inputs nixpkgs -rebuilds
./nixos-impact -flake /etc/nixos -host myhost -json
```

Compares the existing locked configuration with a temporary updated lock. No activation or explicit system build. Nix may download inputs, write derivations, or perform import-from-derivation builds. Only evaluate trusted flakes. Existing flake.lock required. Local directory only; ordinary Nix Git flake tracking rules apply. Avoid editing the flake concurrently.

Scope: environment.systemPackages, users.users.*.packages, kernel and systemd. Not a complete runtime closure; service-specific and Home Manager packages may be absent. Same pname grouped; multiple versions retained; same-version derivation changes are not necessarily rebuilds. Text hides those by default; JSON includes them. No version ordering inference.

Go unit tests cover diff and deduplication. No live Nix integration test was possible in the development environment.
