# Sample configurations

Both folders are made up for this project. The names end in `.example` or `.test`, and the addresses
are from the ranges reserved for documentation, so nothing here points to a real computer.

- `orchard/.ssh/config` is the sample that the application opens with **Try the sample**. It contains
  problems on purpose: a missing key, a ProxyJump loop, a recursive Include, a general section that is
  too early, a `Match exec` condition and more.
- `orchard-before/.ssh/config` is an earlier version of it, for trying the comparison.

There are no keys in these folders. The built-in sample pretends that some of the key files exist.

`report.md`, `report.json` and `orchard.snapshot.json` are what the application saves for the sample.
`go test ./internal/app -update` writes them again.
