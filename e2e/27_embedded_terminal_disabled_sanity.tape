# Sanity check that the application remains usable when the embedded terminal is disabled:
# filter groups, filter hosts, edit and delete hosts in YAML storage, and load hosts from ssh_config.
Set Shell bash

# Persist the disabled embedded terminal setting.
Type "gg -f temp -d embedded_terminal"
Enter
Sleep 500ms

# Start the application with mock ssh_config enabled.
Type "gg -f temp -s mock_ssh_config -l debug"
Enter
Sleep 500ms

# Filter groups to select "beta group" using pasted text.
Type "/"
Sleep 100ms
Copy "beta"
Paste
Sleep 100ms
Enter
Sleep 100ms
Enter
Sleep 100ms

# Filter hosts to focus "beta two" using pasted text.
Type "/"
Sleep 100ms
Copy "two"
Paste
Sleep 100ms
Enter
Sleep 100ms

# Edit the focused host, keeping its title so the active filter still matches it.
# Replace the address and description fields using pasted text.
Type "e"
Sleep 100ms
Down
Ctrl+u
Copy "127.0.0.20"
Paste
Down
Ctrl+u
Copy "beta two edited description"
Paste
Ctrl+S
Sleep 100ms

# Clear the host filter and select the first host in the group.
Escape
Sleep 100ms
Up
Sleep 100ms

# Delete "beta one" from YAML storage.
Type "d"
Type "y"
Sleep 100ms

# Open the group list, clear the previous group filter and filter for "ssh_config" using pasted text.
Type "z"
Sleep 100ms
Escape
Sleep 100ms
Type "/"
Sleep 100ms
Copy "ssh"
Paste
Sleep 100ms
Enter
Sleep 100ms
Enter
Sleep 100ms

# Filter hosts in ssh_config group to load and focus "UAT" using pasted text.
Type "/"
Sleep 100ms
Copy "UAT"
Paste
Sleep 100ms
Enter
Sleep 100ms

# Close the application.
Type "q"
Type "y"
