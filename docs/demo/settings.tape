# Look shared by every per-OS demo tape. Sourced at the top of each one.
Set FontSize 16
Set Width 1080
Set Height 640
Set Padding 20
Set Framerate 24
Set TypingSpeed 45ms
Set Theme "Catppuccin Mocha"
Set WindowBar Colorful
Set BorderRadius 10
# Installs and `go test` are slow on a fresh runner, so Wait gets room.
Set WaitTimeout 5m
# The prompt ends in $ (bash), % (zsh) or > (pwsh).
Set WaitPattern /[$%>]$/
