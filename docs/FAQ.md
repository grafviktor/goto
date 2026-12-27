# F.A.Q. #

## General questions ##

**Q: Where can I find the list of supported shortcuts?**

Press question mark (`?`) when you're in the application. You will see all supported key combinations.

**Q: Why when I filter my hosts, I see titles which do not match my filter criteria?**

This is because filter checks Title and Description fields of your hosts.

**Q: How can I use ssh jump hosts or any other sophisticated configuration?**

In general I would advise you to put this configuration into your ssh_config file (this file is usually located in `$HOME/.ssh/config`) and enable ssh_config support in the app. Another option is to insert your ssh command right into the Address field of a specific host, though it'll look a bit messy, it will work.

**Q: When I add a new host, the default identity file is set to id_rsa. However I want to use ED25519 key instead. How can I do that?**

The application fully relies on your current ssh settings. Please execute `ssh -G yourhostname` command and check the first identity file name. This is exactly what you get in GoTo.
```bash
ssh -G yourhostname | grep identityfile -m 1
# => identityfile ~/.ssh/id_rsa
```
To change that, update your `$HOME/.ssh/config` to something like below:
```
Host *
  IdentityFile ~/.ssh/id_ed25519
  IdentityFile ~/.ssh/id_rsa
```

**Q: I don't like typing password every time I connect to my ssh server. How can I save the passwords?**

You cannot. The author of this application is not a security expert and can't take the risk of storing someone's sensitive data. You can tweak the app and integrate `sshpass` if you wish. But I would recommend relying on ssh identity files instead.

**Q: Are there any viruses or trojans in the app?**

There are not. What the app does - it builds the list of hosts based on your ssh_config and hosts.yaml files. Essentially it's just a wrapper around `ssh` command. Once you hit enter on a certain host, the app transfers your session control to another process which is your ssh utility. However, GoTo does read ssh process output for logging. You can check what's exactly read by running the command in debug mode and checking the app.log file.

The app does not send or request anything from the network.

**Q: I do not want to use binary builds you provided. How can build the app myself?**

It's very easy. Make sure that `go` and `make` are installed in your system. Just clone the repo and and run `make build`. I also suggest you to read through the Makefile, it's well commented and self-explanatory.

**Q: Which library do you use in order to render UI components?**

Please see "[bubbletea](https://github.com/charmbracelet/bubbletea/)" and "[bubbles](https://github.com/charmbracelet/bubbles)".

**Q: Can I make the application open the host list instead of the group list on startup?**

Yes. By default, the group list opens on startup when groups are available. To show the host list instead, set `screen_start` to `hosts` in `state.yaml` in the application home folder:

```yaml
screen_start: hosts
```

To restore the default behavior, set `screen_start: groups` or remove the setting.

## OpenSSH client configuration file support ##

**Q: Why was ssh_config support added?**

GoTo keeps all hosts in a yaml file. The number of supported options in yaml is limited and it would be difficult to extend the application to support every option which is available in ssh_config. Since release 1.4.0 GoTo supports 2 storage types - yaml file and ssh_config (which is your `$HOME/.ssh/config`). When the application starts, it reads hosts from both files and displays these hosts in the UI.

**Q: I don't like the app reading my `~/.ssh/config`. How can I disable that?**

Just execute the command below to disable this feature. The next time you run the app, it will not read your ssh_config.
```bash
gg -d ssh_config
```
To re-enable this feature, execute:
```bash
gg -e ssh_config
```

**Q: How can I manually set path to my ssh_config file?**

You have 3 options:
1. Use `-s` key to define ssh_config file location. This approach is good when you want to quickly test something.
2. Use `--set-ssh-config-path` key to permanently set ssh_config file location.
3. Another way is to define environment variable with name: `GG_SSH_CONFIG_FILE_PATH`. For instance:
    ```bash
    export GG_SSH_CONFIG_FILE_PATH="/mnt/c/Users/D.Vader/.ssh/config"
    ```
Please note that ssh config path can also be a URL. Please read more about this feature in a dedicated [documentation file](SSH_CONFIG.md).

**Q: Can I assign a specific group to a host which is located in my ssh_config?**

Yes, you can! By default, the group name for SSH hosts is taken from the filename where those hosts are defined: hosts from your main `$HOME/.ssh/config` file are put into the `ssh_config` group, and hosts from included files are grouped by the included file name. However, you can assign them to any group you want by adding meta comments to the host's definition block. This overrides the default group from the filename. Currently only 2 meta comments are supported: `GG:GROUP` and `GG:DESCRIPTION`. Here is an example:

```
Host SOME_HOST_ALIAS
  # GG:GROUP Production
  # GG:DESCRIPTION Shadow Prod Machine
  User appuser
  HostName production2.intranet
  Port 2222
  IdentityFile /home/user/.ssh/id_rsa_prod
```

Once the application runs, you will find your host in group with name "Production" (press `z` to display the group list). The description will be "Shadow Prod machine".

See more about groups in [this document](GROUPS.md).

**Q: Why can't I edit hosts, which were loaded from `~/.ssh/config`?**

AI says that there are over 100 supported configuration options in ssh_config. The UI which could support all these options would look rather complex. If you want to change hosts loaded from your ssh config, edit your ssh_config file directly using your favorite text editor and restart `goto`, to update the changes.

## Embedded terminal ##

**Q: How do I copy text from an SSH session to the clipboard?**

When the embedded terminal is enabled, SSH sessions run inside the application. To copy text, select it with your mouse and the selection is copied to the OS clipboard automatically. If you want the system's own selection behavior instead, hold the `Shift` key while selecting. Note that not all terminals support this, so it may not work in every environment.

If you prefer the previous behavior, you can disable the embedded terminal, so SSH sessions open in your system terminal again:
```bash
gg -d embedded_terminal
```

**Q: Can I run several SSH sessions at the same time?**

Yes, when the embedded terminal is enabled. Press `Ctrl+b` to show the host list beside the current session, pick another host and connect. The new session opens in a new tab and gets the focus.

To switch between sessions:

* click the title of a session with the left mouse button;
* press `Ctrl+PageDown` to focus the next session;
* press `Ctrl+PageUp` to focus the previous session.

Some terminal emulators (for example, the macOS Terminal) intercept `Ctrl+PageUp` and `Ctrl+PageDown`. If the keys do not work for you, click the title of a session instead.

**Q: How can I change keyboard shortcuts?**

Session shortcuts are stored in `keybindings.yaml` in the application home folder (where `state.yaml` and `hosts.yaml` are located). The file is created automatically on startup with the default values:

```yaml
keybindings:
  session_next_tab: ctrl+pgdown
  session_previous_tab: ctrl+pgup
  session_toggle_sidebar: ctrl+b
```

Only these three session actions can be redefined; all other shortcuts are fixed. Edit the values in `keybindings.yaml` and restart the application to apply the changes. If a value is missing or empty, its default is used; if the file cannot be parsed, all shortcuts fall back to their defaults.
