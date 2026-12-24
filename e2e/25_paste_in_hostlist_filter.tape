# This test verifies that the host list accepts pasted text while filtering hosts.
Set Shell bash

# Disable ssh_config first so only hosts from the YAML fixture are displayed.
Type "gg -f temp -d ssh_config"
Enter
Sleep 100ms

# Start the application.
Type "gg -f temp -l debug"
Enter
Sleep 100ms

# Enter filter mode and paste the filter value.
Type "/"
Sleep 100ms
Copy "beta"
Paste
Sleep 100ms

# Apply the filter and delete the matched host.
Enter
Sleep 100ms
Type "d"
Type "y"
Sleep 100ms

# Close the application.
Type "q"
Type "y"
