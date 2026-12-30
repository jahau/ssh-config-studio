# SSH configuration report

Made with SSH Config Studio 0.1.0. No host was contacted, no key was read and no command was run.

Names, addresses, users and paths are replaced with numbered placeholders.

## Hosts

| Host | Address | User | Port | Connects through | Key files | Other settings |
| --- | --- | --- | --- | --- | --- | --- |
| host-1 | address-1 | user-1 | 22 | – | – | ServerAliveInterval, AddKeysToAgent |
| host-2 | address-2 | user-2 | 22 | host-4 | – | ServerAliveInterval, AddKeysToAgent |
| host-3 | address-3 | user-3 | 22 | host-4 → host-2 | path-1 (missing) | ServerAliveInterval, AddKeysToAgent |
| host-4 (uncertain) | address-4 | user-2 | 2222 | – | path-2 (present) | ServerAliveInterval, AddKeysToAgent |
| host-5 | address-5 | user-4 | 22 | host-4 | path-3 (too-open) | ServerAliveInterval, AddKeysToAgent |
| host-6 | address-6 | user-3 | 22 | host-4 → host-5 | path-4 (missing) | ServerAliveInterval, AddKeysToAgent |
| host-7 | address-7 | user-3 | 22 | – | – | ProxyCommand, ServerAliveInterval, AddKeysToAgent |
| host-8 | address-8 | user-3 | 22 | host-8 → host-9 (loop) | – | ServerAliveInterval, AddKeysToAgent |
| host-9 | address-9 | user-3 | 22 | host-9 → host-8 (loop) | – | ServerAliveInterval, AddKeysToAgent |
| host-10 | address-10 | user-3 | 22 | – | – | ServerAliveInterval, AddKeysToAgent |

“Uncertain” means that a Match condition was not evaluated and could change the settings.

## Findings

- **error** file-1, line 15: IdentityFile “path-3”: other users have access to the file, so OpenSSH does not use the key.
- **error** file-1, line 30: ProxyJump loop: host-8 → host-9 → host-8. ssh cannot connect to these hosts.
- **error** file-2, line 9: “file-1” is already being read, so this Include is recursive. It was skipped. OpenSSH stops with an error after 16 levels.
- **warning** file-1, line 20: IdentityFile “path-4”: the file does not exist.
- **warning** file-1, line 51: User for “host-10” has no effect: a more general section sets it earlier, on line 44. Move general sections to the end.
- **warning** file-2, line 6: Port is set twice in this section with different values. The first one is used, on line 5.
- **warning** file-3, line 9: IdentityFile “path-1”: the file does not exist.
- **notice** file-1, line 24: ProxyCommand was not run. The way it connects is not part of the jump graph.
- **notice** file-1, line 36: This Match line uses exec, which this application does not evaluate. Settings in the section are listed as possible, not as effective. The exec command was not run.

## Files

- file-1, 51 lines
- file-2, 9 lines
- file-3, 9 lines
