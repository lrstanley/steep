# Lots of output, then less and vim.
Set Shell "bash"
Set Framerate 50

Type "for i in $(seq 1 400); do printf '\e[3%dmline %d\e[0m\n' $((i % 6 + 1)) $i; done"
Enter
Sleep 2s

Type "seq 1 2000 > numbers.txt"
Enter
Sleep 500ms

Type "less numbers.txt"
Enter
Sleep 1s
PageDown@300ms 10
Type "/1500"
Enter
Sleep 1s
Type "G"
Sleep 1s
Type "q"
Sleep 500ms

Type "vim -u NONE numbers.txt"
Enter
Sleep 1s
Down@100ms 20
Type "dd"
Sleep 500ms
Type "Oinserted by the tape"
Escape
Sleep 1s
Type ":%s/0/zero/g"
Enter
Sleep 1s
PageDown@300ms 5
Type ":q!"
Enter
Sleep 500ms

Type "ls -l --color=always /usr/bin | head -40"
Enter
Sleep 2s

Type "clear"
Enter
Type "for i in $(seq 1 100); do printf '\r\e[36m%3d%%\e[0m ' $i; sleep 0.04; done; echo"
Enter
Sleep 6s
