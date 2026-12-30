# Security and privacy

A configuration can come from someone else, so all of its contents are treated as untrusted.

## What the application does not do

- **It runs nothing from a configuration.** `Match exec`, `ProxyCommand`, `LocalCommand`,
  `RemoteCommand` and `KnownHostsCommand` are only text.
- **It starts no SSH session and uses no network.** There is no telemetry and no update check. Host names
  are not looked up. On Windows, network paths (`\\server\share`) in a configuration are not opened,
  because asking whether such a file exists would already contact the server.
- **It does not read private keys.** For `IdentityFile`, only the existence, type and permissions are
  checked. An Include pattern such as `~/.ssh/*` can match keys. Files with typical key names and files
  that `IdentityFile` names are not opened. For any other file, the first 27 bytes are looked at. If
  they are the header of a key, reading stops there, before the key data.
- **It does not change your SSH files.** It writes only the snapshot or report that you save. It
  refuses to save into a `.ssh` folder or over an open configuration.

## How it is limited

- File size, line length, Include depth, number of files and settings, folder entries, route length and
  graph size have [limits](docs/supported-syntax.md#limits).
- Pipes, devices and folders are not opened as files.
- The interface can call only a fixed list of functions. It cannot name a path: those come from the file
  dialogs and the command line.
- The interface shows configuration text as text. Its content security policy allows only the files
  inside the program.
- Snapshot files are checked for format, version, size and unknown contents before they are used.

## What to keep in mind

- **Snapshots contain names, addresses, paths and commands in clear text.** Commands can contain
  passwords. Reports are made for sharing, snapshots are not.
- A report without clear text still shows the structure: number of hosts, ports, connections, the names
  of settings, and line numbers.
- A drive letter on Windows, or a mounted folder on Linux, can belong to another computer. The
  application cannot always tell.
- The window uses the web view of the system: WebKitGTK on Linux and Microsoft WebView2 on Windows.
  Security updates for it come with the system. WebView2 is a Microsoft component with
  [its own data collection](https://learn.microsoft.com/microsoft-edge/webview2/concepts/data-privacy),
  which this application does not control.

## Reporting a problem

Please use [private vulnerability reporting](https://github.com/jahau/ssh-config-studio/security/advisories/new)
instead of a public issue. If that page is not available, open an issue that asks for a contact and
leaves out the details.
