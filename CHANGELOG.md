# Changelog

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.1.0] - 2026-12-30

First version.

- Settings of each host with the file and line they come from, including ignored values
- Include lines, `Host` patterns, and `Match` with `all`, `host` and `originalhost`
- Other `Match` conditions are marked as not evaluated, and their settings as possible
- ProxyJump graph with loops, usable with the keyboard, and as a list
- Findings for key files, Include lines, ProxyJump, settings without effect and syntax errors
- Comparison of two snapshots or configuration files
- Report in Markdown or JSON that hides names, addresses, users and paths by default
- Built-in sample configuration
