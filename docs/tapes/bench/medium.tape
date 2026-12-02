# A few commands with colored output.
Set Shell "bash"
Set Framerate 50

Type "printf '\e[1;32mok\e[0m %s\n' build lint test"
Enter
Sleep 1s

Type "seq 1 60 | paste -sd ' '"
Enter
Sleep 1s

Type "ls -l --color=always /usr/share | head -12"
Enter
Sleep 2s

Type "clear"
Enter
Sleep 500ms

Type "for i in $(seq 1 30); do printf '\e[3%dm%02d\e[0m ' $((i % 6 + 1)) $i; sleep 0.1; done; echo"
Enter
Sleep 4s
