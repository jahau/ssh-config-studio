# SSH Config Studio

[![CI](https://github.com/jahau/ssh-config-studio/actions/workflows/ci.yml/badge.svg)](https://github.com/jahau/ssh-config-studio/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/jahau/ssh-config-studio)](https://github.com/jahau/ssh-config-studio/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

A desktop application that shows what an OpenSSH client configuration does: which settings each host
gets and from which line, how ProxyJump connects the hosts, and what is wrong. It works on your
computer only. It connects to no host, runs no command from the configuration, never reads the key data
of a private key, and does not change your SSH files.

![Looking through a sample configuration: hosts, jump graph and findings](docs/media/demo.gif)

## Install

Download the archive for your system from the
[releases page](https://github.com/jahau/ssh-config-studio/releases), check it with
`sha256sum -c *.sha256`, unpack it and start `ssh-config-studio`.

| System | Needs | Status |
| --- | --- | --- |
| Linux (x86-64) | GTK 3 and WebKitGTK 4.1: `libwebkit2gtk-4.1-0` on Debian 12, Ubuntu 22.04 or newer; `webkit2gtk4.1` on Fedora | Tested |
| Windows 10 and 11 (x86-64) | [WebView2 runtime](https://developer.microsoft.com/microsoft-edge/webview2/), part of Windows 11 | Tested automatically in CI only |
| macOS | | **Not tested.** There is no package. The code has macOS paths in its tests, but the application has not been run there. |

The programs are not signed, so Windows may warn about an unknown publisher.

To build it yourself, see [CONTRIBUTING.md](CONTRIBUTING.md).

## Use

Start the application and open a configuration, or choose **Try the sample**. You can also name the
file on the command line:

```bash
ssh-config-studio ~/.ssh/config
ssh-config-studio --home /mnt/old-laptop/home/ann /mnt/old-laptop/home/ann/.ssh/config
ssh-config-studio --compare before.json ~/.ssh/config
```

`--home` says what `~` stands for. Without it, that is the folder above `.ssh`, or your home folder
if the file is somewhere else.

| View | What it shows |
| --- | --- |
| **Hosts** | The settings of each host with file and line, including values that are ignored because an earlier line comes first. Any other name can be looked up, too. |
| **Jump graph** | The ProxyJump connections, with loops marked, as a picture and as a list |
| **Findings** | Problems and everything that was not evaluated or checked |
| **Files** | The configuration and its included files, with the lines that have findings marked |
| **Compare** | How the settings of each host differ between two snapshots or files |
| **Report** | A summary to share, with a preview |

![The settings of a host and the lines they come from](docs/media/hosts.png)

![The ProxyJump graph with a loop](docs/media/graph.png)

Everything works with the keyboard: `Tab` and the arrow keys move, `Enter` opens, `Ctrl+O` opens a
file and `F5` reads it again. The colors follow the light or dark setting of the system.

## What it finds

- Key files that are missing, are folders, or can be read by other users
- Include lines that are recursive, too deep, match nothing or lead to a key
- ProxyJump loops, also those caused by a general section such as `Host *`
- Settings without effect: a general section comes too early, a host has two sections with different
  values, a setting is repeated, or ProxyJump and ProxyCommand exclude each other
- Unknown keywords, open quotation marks, missing values, invalid ports and jump hosts
- `Match` conditions that were not evaluated

## What it understands

The application evaluates a [documented part of ssh_config](docs/supported-syntax.md): `Host`,
`Include`, `HostName`, `User`, `Port`, `IdentityFile`, `ProxyJump` and `Match` with `all`, `host` and
`originalhost`. Other OpenSSH keywords are shown with their source, by the same first-value rule, but
their values are not interpreted.

Other `Match` conditions, such as `exec` and `user`, are **not evaluated**. Settings in such a section
are never presented as effective. They are listed as "possible", and the host is marked as uncertain.

A test compares the results for these keywords with `ssh -G` from an installed OpenSSH, for
hand-written cases and for 300 generated configurations.

Limits that are good to know:

- The system-wide file (`/etc/ssh/ssh_config`), command line options and built-in defaults are not
  added. Open the system-wide file separately if you need it.
- Environment variables and most `%` tokens are not evaluated. The affected line is listed as not checked.
- `ssh -G <host>` on your computer is the final answer for one host. Note that it runs the commands of
  `Match exec`.

## Snapshots and reports

A **snapshot** stores the evaluated settings for a later comparison. It has names, addresses, paths
and commands in clear text, so keep it private. The file can be read only by you.

A **report** is made for sharing. Names, addresses, users and paths become placeholders such as
`host-1`, unless you select them. Commands, environment values and words that the application does not
know are never included. The preview shows exactly what is saved. See an
[example](examples/report.md).

Neither can be saved into a `.ssh` folder or over an open configuration file.

## Privacy and security

Nothing is sent anywhere: there is no telemetry and no update check. Paths to other computers
(`\\server\share`) are not opened on Windows, because that alone would contact them. The size of files,
the depth of Include lines and the size of the graph are limited. [SECURITY.md](SECURITY.md) has the
details and says how to report a problem.

## License

[MIT](LICENSE). The built program includes [other open-source software](THIRD-PARTY-NOTICES.txt).
SSH Config Studio is not part of the OpenSSH project.
