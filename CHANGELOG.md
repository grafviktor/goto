# Changelog

**[v1.8.0](https://github.com/grafviktor/goto/compare/v1.7.1...v1.8.0) - 2026-12-27**

* Support multiple SSH sessions in tabs when the embedded terminal is enabled [[details](https://github.com/grafviktor/goto/issues/160)].
* Group hosts from included SSH config files by the included file name [[details](https://github.com/grafviktor/goto/issues/176)].
* Add a `screen_start` setting in `state.yaml` to choose the group or host list on startup [[details](https://github.com/grafviktor/goto/issues/164)].
* Fix connecting to SSH config hosts defined with multiple aliases [[details](https://github.com/grafviktor/goto/issues/175)].
* Fix pasting from the clipboard in the host editor and filter fields.

_Notes_

* Multiple SSH sessions require the embedded terminal, which is enabled by default. Press `Ctrl+b` to open the host list beside the current session and start another session in a new tab; switch tabs with `Ctrl+PageUp`/`Ctrl+PageDown` or click a tab title when mouse support is enabled.
* Session shortcuts are loaded from `keybindings.yaml`, which is created automatically if missing; change `session_toggle_sidebar`, `session_next_tab`, or `session_previous_tab` there if they conflict with your terminal or remote applications. `Ctrl+b` is no longer sent to the remote session while a session is active, and some terminals intercept `Ctrl+PageUp`/`Ctrl+PageDown`.
* Hosts from included SSH config files are grouped by the included file name. Hosts from the root file remain in the `ssh_config` group, and `# GG:GROUP` comments still override the generated group.
* `screen_start` defaults to `groups`, so existing state files keep opening the group list. Set `screen_start: hosts` in `state.yaml` to open the host list on startup; the group list remains available with `z`. If no groups exist, the host list opens even when `screen_start` is `groups`.

**[v1.7.1](https://github.com/grafviktor/goto/compare/v1.7.0...v1.7.1) - 2026-11-28**

* Fix a crash on Windows when the embedded terminal is enabled and the host name cannot be resolved [[details](https://github.com/grafviktor/goto/issues/171)].
* Fix `Include` directives with recursive `**` globs matching only one directory level deep [[details](https://github.com/grafviktor/goto/issues/148)].
* Fix filter highlighting underlining the wrong number of symbols for hosts with non-ASCII titles [[details](https://github.com/grafviktor/goto/issues/167)].
* Fix Homebrew warnings about deprecated `postflight` usage in the generated cask [[details](https://github.com/grafviktor/goto/issues/157)].

**[v1.7.0](https://github.com/grafviktor/goto/compare/v1.6.1...v1.7.0) - 2026-11-15**

* Render SSH sessions inside the application instead of an external terminal [[details](https://github.com/grafviktor/goto/issues/152)].
* Show the group, host, and alias in the SSH status line, and copy selected text to the clipboard [[details](https://github.com/grafviktor/goto/issues/155)].
* Open the group list on startup when at least one group is defined, and restore the last selected group [[details](https://github.com/grafviktor/goto/issues/104)].
* Add mouse support for selecting hosts, groups, and host editor fields; double-click a host to connect [[details](https://github.com/grafviktor/goto/issues/135)].
* Add Ctrl+j and Ctrl+k shortcuts for moving between host editor fields [[details](https://github.com/grafviktor/goto/issues/92)].

_Notes_

* The embedded terminal is enabled by default, so SSH sessions now run inside the application. Text selected with the mouse is copied to the OS clipboard automatically. Hold Shift to use the system selection instead. To fallback to system terminal, run `gg -d embedded_terminal`.
* On startup, if there is at least one group of hosts in your storage, the list of groups is shown.
* Mouse support in the host list, group list, and host editor is experimental and limited. It is disabled by default; enable it with `gg -e mouse`.

_Breaking changes_

* The state file key `selected` was renamed to `selected_host_index` in `state.yaml`. After the upgrade, the previously selected host is not pre-selected on the first run. Subsequent runs work as expected.

**[v1.6.1](https://github.com/grafviktor/goto/compare/v1.6.0...v1.6.1) - 2026-06-08**

* Fix ssh-copy-id (`t` shortcut) command for hosts loaded from a custom ssh_config location [[details](https://github.com/grafviktor/goto/issues/149)].

**[v1.6.0](https://github.com/grafviktor/goto/compare/v1.5.1...v1.6.0) - 2026-05-31**

* Fix a crash when parsing malformed SSH config files
 [[details](https://github.com/grafviktor/goto/issues/142)].
* Support tilde paths (e.g. `Include ~/.ssh/included_config`) in SSH config files [[details](https://github.com/grafviktor/goto/issues/140)].
* Improve error handling on Windows [[details](https://github.com/grafviktor/goto/issues/137)].
* Migrate to Bubble Tea v2 [[details](https://github.com/grafviktor/goto/issues/136)].
* Build .deb, .rpm, and Homebrew packages with GoReleaser [[details](https://github.com/grafviktor/goto/issues/128)].

**[v1.5.1](https://github.com/grafviktor/goto/compare/v1.5.0...v1.5.1) - 2026-01-20**

* Remove fuzzy filtering from the host list [[details](https://github.com/grafviktor/goto/issues/133)].
* Prevent reading SSH host configuration from remote hosts when ssh_config is disabled [[details](https://github.com/grafviktor/goto/issues/130)].
* Show identity file path and network port for hosts loaded from ssh_config [[details](https://github.com/grafviktor/goto/issues/123)].

**[v1.5.0](https://github.com/grafviktor/goto/compare/v1.4.1...v1.5.0) - 2025-11-27**

* SSH config can be located on a remote host, supported protocols: http(s), ftp [[details](https://github.com/grafviktor/goto/issues/97)].
* You can use filter in groups view [[details](https://github.com/grafviktor/goto/issues/91)].
* UI themes support. 2 themes included: "nord" and "solarized-dark" [[details](https://github.com/grafviktor/goto/issues/89)].
* It's now possible to filter hosts by hostname [[details](https://github.com/grafviktor/goto/issues/118)].

**[v1.4.1](https://github.com/grafviktor/goto/compare/v1.4.0...v1.4.1) - 2025-06-21**

* Fix issues which were uncovered in ssh_config parser [[details](https://github.com/grafviktor/goto/issues/102)].

**[v1.4.0](https://github.com/grafviktor/goto/compare/v1.3.0...v1.4.0) - 2025-06-12**

* Display hosts from `~/.ssh/config` file [[details](https://github.com/grafviktor/goto/issues/45)].
* Various minor improvements and bugfixes.

**[v1.3.0](https://github.com/grafviktor/goto/compare/v1.2.0...v1.3.0) - 2025-02-25**

* Can now organize hosts into groups using `Group` input field [[details](https://github.com/grafviktor/goto/issues/66)].
* Resolve various issues on Windows platform; remove polling cycle which was used to track terminal size [[details](https://github.com/grafviktor/goto/issues/78)].
* Fix filtering mode issue when duplicate host appeared in the list [[details](https://github.com/grafviktor/goto/issues/84)].
* Various minor improvements and bugfixes.

**[v1.2.0](https://github.com/grafviktor/goto/compare/v1.1.0...v1.2.0) - 2024-09-30**

* Description field is now collapsible, press `v` to toggle the layout [[details](https://github.com/grafviktor/goto/issues/61)].
* You can invoke `ssh-copy-id` command for selected host by pressing `t` [[details](https://github.com/grafviktor/goto/issues/47)] _In test mode for Windows OS_.
* This release contains a fix for complex ssh commands containing quotes [[details](https://github.com/grafviktor/goto/issues/75)].
* Various minor improvements and bugfixes, including host focusing issues [[details](https://github.com/grafviktor/goto/issues/70)].

**[v1.1.0](https://github.com/grafviktor/goto/compare/v1.0.0...v1.1.0) - 2024-05-01**

* Support custom SSH parameters [[details](https://github.com/grafviktor/goto/issues/39)].
* Preserve host order when filter is enabled [[details](https://github.com/grafviktor/goto/issues/58)].
* Take default SSH parameters from system SSH configuration [[details](https://github.com/grafviktor/goto/issues/60)].
* Various minor improvements.

**[v1.0.0](https://github.com/grafviktor/goto/compare/v0.4.1...v1.0.0) - 2024-02-08**

* Adjust help menu, disable certain shortcuts when the operation is not available in current context [[details](https://github.com/grafviktor/goto/issues/43)].
* Disable automatic value copying from 'Title' to 'Host' input when the host is not new [[details](https://github.com/grafviktor/goto/issues/49)].
* Automate deb package building [[details](https://github.com/grafviktor/goto/issues/44)].
* Improve logging [[details](https://github.com/grafviktor/goto/issues/35)].

**[v0.4.1](https://github.com/grafviktor/goto/compare/v0.4.0...v0.4.1) - 2024-01-16**

* Fix an application title issue when filtering [[details](https://github.com/grafviktor/goto/issues/37)].
* Add rpm package support.

**[v0.4.0](https://github.com/grafviktor/goto/compare/v0.3.0...v0.4.0) - 2024-01-02**

* Display a confirmation dialog when delete a host from the database [[details](https://github.com/grafviktor/goto/pull/31)].
* Add validation rules for user input [[details](https://github.com/grafviktor/goto/pull/34)].
* When ssh throws an error user can see the full error message [[details](https://github.com/grafviktor/goto/pull/30)].
* Application title displays the ssh command which is going to be executed [[details](https://github.com/grafviktor/goto/pull/27)].

**[v0.3.0](https://github.com/grafviktor/goto/compare/v0.2.0...v0.3.0) - 2023-11-26**

* Fix a problem which led to broken cmd.exe UI on Windows platform [[details](https://github.com/grafviktor/goto/pull/14)].
* Introduce linter rules and add unit test coverage report.

**[v0.2.0](https://github.com/grafviktor/goto/compare/v0.1.2...v0.2.0) - 2023-11-11**

* The Application supports environment and command line parameters [[details](https://github.com/grafviktor/goto/issues/8)].
* Fix terminal resizing problem on Windows platform [[details](https://github.com/grafviktor/goto/issues/5)].

**[v0.1.2](https://github.com/grafviktor/goto/compare/v0.1.1...v0.1.2) - 2023-11-01**

* Resolve a problem with dissapearing host list when filter is enabled and a user is modifying the collection [[details](https://github.com/grafviktor/goto/issues/3)].

**v0.1.1 - 2023-10-30**

* Fix a focusing issue when saving an existing item using a different title [[details](https://github.com/grafviktor/goto/issues/1)].
