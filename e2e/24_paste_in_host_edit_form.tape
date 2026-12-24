# This test verifies that the host edit form accepts text pasted using the VHS Paste command.
Set Shell bash

# Disable ssh_config first so the application starts with an empty host list.
Type "gg -f temp -d ssh_config"
Enter
Sleep 100ms

# Start the application.
Type "gg -f temp -l debug"
Enter
Sleep 100ms

# Create a host which will be edited using pasted values.
Type "n"
Sleep 100ms
Type "original host"
Down
Ctrl+u
Type "127.0.0.1"
Down
Type "original description"
Ctrl+S
Sleep 100ms

# Open the edit form for the created host and replace its values using the Paste command.
Type "e"
Sleep 100ms
Ctrl+u
Copy "pasted host"
Paste
Down
Ctrl+u
Copy "127.0.0.2"
Paste
Down
Ctrl+u
Copy "pasted host description"
Paste
Ctrl+S
Sleep 100ms

# Close the application.
Type "q"
Type "y"
