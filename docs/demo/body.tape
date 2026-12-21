# The part of every per-OS demo that runs after forge is installed.
# Every command here works unchanged in pwsh, bash and zsh.
# Sourced by linux.tape, macos.tape and windows.tape.
Hide
Type "clear"
Enter
Show

Sleep 500ms
Type "forge --version"
Enter
Wait
Sleep 1s

Type "forge new greet -t go-cli -m github.com/me/greet --no-git"
Enter
Wait
Sleep 2s

Type "cd greet"
Enter
Wait
Sleep 500ms

Type "go run ./cmd/greet"
Enter
Wait
Sleep 2s

Type "go test ./..."
Enter
Wait
Sleep 4s
