# This test verifies that the group list accepts pasted text while filtering groups.
Set Shell bash

# Disable ssh_config first so only groups from the YAML fixture are displayed.
Type "gg -f temp -d ssh_config"
Enter
Sleep 100ms

# Start the application. The group list opens because there is more than one group.
Type "gg -f temp -l debug"
Enter
Sleep 100ms

# Enter filter mode and paste the group name.
Type "/"
Sleep 100ms
Copy "beta group"
Paste
Sleep 100ms

# Apply the filter and select the matched group.
Enter
Sleep 100ms
Enter
Sleep 100ms

# Close the application.
Type "q"
Type "y"
