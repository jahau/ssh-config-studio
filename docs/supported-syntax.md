# Supported syntax

This page describes how SSH Config Studio reads a client configuration. The rules follow
`ssh_config(5)` and were compared with OpenSSH 9.6.

## Lines

- A keyword and its values are separated by white space or one `=`. Keywords are not case sensitive.
- Values with spaces need single or double quotation marks, or a backslash before each space.
- A backslash also works before a quotation mark or another backslash. So a Windows path such as
  `C:\Users\ann` is read as written, but `\\server` becomes `\server`.
- `#` starts a comment at the beginning of a line or of a word.
- Commands (`ProxyCommand`, `LocalCommand`, `RemoteCommand`, `KnownHostsCommand`) are the whole rest of
  the line, including `#` and quotation marks.
- `ProxyJump` ends at the first space or `#`. Quotation marks would be part of the value.

A line that cannot be read is listed as a finding and has no effect. OpenSSH stops at such a line.
After a broken `Host` or `Match` line, the following settings are not used for any host.

## Which value counts

For each setting, the first value that applies to the host is used. `IdentityFile`, `CertificateFile`,
`LocalForward`, `RemoteForward`, `DynamicForward` and `SendEnv` collect all values instead.

`ProxyJump` and `ProxyCommand` exclude each other, and the first one counts. After `ProxyJump none`, a
later `ProxyCommand` still counts.

## Keywords

| Keyword | Evaluated |
| --- | --- |
| `Host` | Patterns with `*` and `?`, and negation with `!`. Upper and lower case are different. |
| `Match all`, `Match host`, `Match originalhost` | Pattern lists and negation. `Match host` uses the `HostName` that is known at that line. |
| `Match` with anything else | **No.** The section is "possible" unless another condition rules it out. |
| `Include` | `~`, `*`, `?`, `[…]`, several paths on a line, inside sections. Relative paths start in `~/.ssh`. |
| `HostName` | `%h` and `%%` |
| `User`, `Port` | Yes. Port numbers only, no service names. |
| `IdentityFile` | `~`, `%d`, `%h`, `%n`, `%p`, `%r` (when `User` is set) and `%%`. Only the existence, type and permissions of the file are checked. |
| `ProxyJump` | Lists of `[user@]host[:port]` and `ssh://` addresses, `none`, `%h`, `%n`, `%p`, `%r` |
| `ProxyCommand` | Shown, never run |
| `IgnoreUnknown` | Yes, when it is before the first section or in the same section |
| Other OpenSSH keywords | Shown with their source, not interpreted |

Not evaluated: `${VARIABLES}`, other `%` tokens, `~user`, `__PROGRAMDATA__`, `CanonicalizeHostname` and
the second reading of the file that it causes, `Tag`, and names in DNS or `known_hosts`.

## Routes

For `ProxyJump a,b`, ssh connects to `a`, from there to `b`, and from there to the host. Only the first
hop is looked up in the configuration again, because ssh passes the rest of the list on. A loop is
reported when this leads back to a host that is already part of the route.

The graph also shows sections with wildcards that set `ProxyJump`, with a dashed outline. Jump hosts
that no `Host` line names have a dashed outline, too.

## Limits

| What | Limit |
| --- | --- |
| Size of one file | 1 MiB |
| Length of a line | 16 KiB |
| Nested Include levels | 16, as in OpenSSH |
| Files read | 256 |
| Settings | 20,000 |
| Folder entries for one Include pattern | 10,000 |
| Hosts in the list | 2,000 |
| Hops of a route | 64 |
| Hosts and connections in the graph | 500 and 2,000 |
| Snapshot file | 32 MiB |

When a limit is reached, the application says so and marks the results as incomplete.
