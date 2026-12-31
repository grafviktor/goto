Set PlaybackSpeed 1
Output edit_and_connect.gif

Set Shell "bash"
Set FontSize 13
Set Width 600
Set Height 400
Set Padding 10
Set LoopOffset 55%

Hide

Type "gg --set-theme solarized-dark"
Enter
Sleep 100ms
Type clear
Enter

Show
Sleep 1
Type "gg"
Sleep 1
Enter
Sleep 2s

Down
Sleep 1s
Up
Sleep 1s

# Edit host kernel.org
Type "e"
Sleep 2s
Down
Sleep 1s
Ctrl+u
Sleep 1s
Type "localhost"
Sleep 1s
Ctrl+s
Sleep 3s

# Connect to host kernel.org
Enter
Sleep 1s
# Run top
Type "top"
Sleep 1s
Enter
Sleep 3s

# Open sidebar
Ctrl+b
Sleep 1s

# Connect to host microsoft.com
Down
Sleep 1s
Enter
Sleep 1s
# Run vmstat
Type "vmstat 1"
Sleep 1s
Enter
Sleep 3s

# Switch between hosts
Ctrl+p
Sleep 1s
Ctrl+n
Sleep 1s
Ctrl+p
Sleep 1s

# Exit
Ctrl+b
Sleep 1s
Type "q"
Sleep 2s
Type "y"
Sleep 1s
