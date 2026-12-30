# License review

Reviewed on 2026-12-30 for the first version. The project is MIT licensed. All parts of the built
program have licences that allow this, provided that their texts are shipped with it. They are in
[THIRD-PARTY-NOTICES.txt](../THIRD-PARTY-NOTICES.txt), which every release archive contains.

`npm run licenses` in `frontend` checks this table against the modules that the builds for Linux,
Windows and macOS use, checks the licences of all npm packages, and writes the notices. CI runs the
same check.

## Go modules in the program

| Module | License | Used for |
| --- | --- | --- |
| `github.com/wailsapp/wails/v2@v2.17.7` | MIT | Application window |
| `github.com/wailsapp/go-webview2@v1.0.22` | MIT | Windows only |
| `github.com/bep/debounce@v1.2.1` | MIT | Windows only |
| `github.com/gabriel-vasile/mimetype@v1.4.16` | MIT | via Wails |
| `github.com/godbus/dbus/v5@v5.1.0` | BSD-2-Clause | Linux only |
| `github.com/google/uuid@v1.6.0` | BSD-3-Clause | Windows only |
| `github.com/go-ole/go-ole@v1.3.0` | MIT | Windows only |
| `github.com/leaanthony/go-ansi-parser@v1.6.1` | MIT | via Wails |
| `github.com/leaanthony/slicer@v1.6.0` | MIT | via Wails |
| `github.com/leaanthony/u@v1.1.1` | MIT | via Wails |
| `github.com/pkg/browser@v0.0.0-20240102092130-5ac0b6a4141c` | BSD-2-Clause | via Wails, not called |
| `github.com/pkg/errors@v0.9.1` | BSD-2-Clause | via Wails |
| `github.com/rivo/uniseg@v0.4.7` | MIT | via Wails |
| `github.com/samber/lo@v1.49.1` | MIT | via Wails |
| `github.com/tkrajina/go-reflector@v0.5.8` | Apache-2.0 | via Wails |
| `git.sr.ht/~jackmordaunt/go-toast/v2@v2.0.3` | MIT OR Unlicense | Windows only |
| `golang.org/x/net@v0.65.0` | BSD-3-Clause | via Wails |
| `golang.org/x/sys@v0.51.0` | BSD-3-Clause | Linux and Windows |
| `golang.org/x/text@v0.45.0` | BSD-3-Clause | via Wails |

The Go standard library is BSD-3-Clause.

## Interface

React, React DOM and Scheduler (MIT). The fonts are those of the operating system.

## Not included

- **Linux:** GTK 3 and WebKitGTK (LGPL) are loaded from the system as shared libraries.
- **Windows:** the WebView2 runtime is part of Windows 11 and comes from Microsoft.
- **OpenSSH:** no code was copied. The rules were written from the `ssh_config(5)` manual page and
  from the observed output of `ssh -G`.
- The icon, the sample configurations, the screenshots and the demonstration were made for this project.
