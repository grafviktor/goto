Set PlaybackSpeed 1
Output ssh_config_show_hosts.gif
Require python3

Set Shell "bash"
Set FontSize 13
Set Width 600
Set Height 400
Set Padding 10
Set LoopOffset 70%

# Run http server and set theme
Hide
Type "mkdir devops"
Enter
Type "cp ssh_config_show_hosts.config devops/ssh_cfg"
Enter
Type "python3 -m http.server 8080 &"
Enter
Sleep 100ms

Type "gg --set-theme nord"
Enter
Sleep 100ms
Type clear
Enter
Show

Sleep 1s

Type "gg --set-ssh-config-path http://127.0.0.1:8080/devops/ssh_cfg"
Sleep 1s
Enter
Sleep 4s

Type "gg"
Sleep 500ms
# Open the app
Enter

# Select ssh_config group
Sleep 100ms
Hide
Down
Enter
Show

Sleep 1s
Down
Sleep 1s
Down
Sleep 1s
Down
Sleep 1s
Escape
Sleep 1s
Type y
Hide
Type "rm -r devops"
Enter