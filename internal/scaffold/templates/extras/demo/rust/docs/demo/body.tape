# The part of every per-OS demo that runs commands in the project.
# Every command here works unchanged in pwsh, bash and zsh.
# Sourced by linux.tape, macos.tape and windows.tape.

# Build once off camera, so the first visible command does not wait on a cold compile.
Hide
Type "cargo build --quiet"
Enter
Wait
Type "clear"
Enter
Show

Sleep 500ms
Type "cargo run --quiet -- --version"
Enter
Wait
Sleep 1s

Type "cargo run --quiet"
Enter
Wait
Sleep 2s

Type "cargo test --quiet"
Enter
Wait
Sleep 4s
