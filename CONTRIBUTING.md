# Contributing

You need Go 1.26 or newer (`go.mod` selects the exact version), Node.js 22.18 or newer, and the
[Wails](https://wails.io) command line tool in the version of `go.mod`:

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.7
```

On Debian and Ubuntu, also install `libgtk-3-dev` and `libwebkit2gtk-4.1-dev`. Leave out
`-tags webkit2_41` on other systems.

```bash
wails dev -tags webkit2_41                   # the application with live reload
go test ./internal/...                       # parser, results, reports and saving
SCS_OPENSSH=1 go test ./internal/oracle      # the same results as the installed ssh
cd frontend && npm run lint && npm test      # the interface
scripts/package.sh                           # the release archive for your system
```

| Folder | Contents |
| --- | --- |
| `internal/fsys` | The only access to files, read-only. Also a file system in memory for tests. |
| `internal/sshconf` | Lines, quoting, patterns, Include and limits |
| `internal/resolve` | Settings of a host, routes, graph and checks |
| `internal/diag` | Findings, with sensitive words marked by kind |
| `internal/snapshot`, `internal/report` | Files to compare and files to share |
| `internal/app` | What the interface can call, and the only place that writes a file |
| `internal/oracle` | Comparison with `ssh -G` |
| `frontend` | The interface: React and TypeScript |
| `examples` | Made-up configurations, also built into the application |

## Rules

1. **Never run, connect or write.** Nothing from a configuration is executed, no host is contacted, and
   no SSH file is changed.
2. **Say what is not evaluated.** A setting that depends on something unknown is "possible", never
   effective.
3. **Keep findings typed.** Text from a configuration goes into a finding with its kind
   (`diag.A`, `diag.P`, …), never into the plain text. Reports depend on that.
4. **Use made-up fixtures.** No test reads the real `~/.ssh`. Use names ending in `.example` and the
   documentation addresses.
5. **Check OpenSSH.** When you change how something is evaluated, add a case to `internal/oracle` and
   update [docs/supported-syntax.md](docs/supported-syntax.md).

After changing the functions or types that the interface uses, run
`wails generate module -tags webkit2_41`. After an intended change of results, run
`go test ./internal/app -update` and look at the difference. After changing dependencies, update
[docs/license-review.md](docs/license-review.md) and run `npm run licenses` in `frontend`.

macOS is not tested yet. Help with that is welcome.
