# Reproducible terminal demo for forge (https://github.com/charmbracelet/vhs).
# Re-record locally with:
#   vhs docs/demo.tape
# Or with Docker (no local vhs/ffmpeg/chromium install needed):
#   CGO_ENABLED=0 go build -buildvcs=false -ldflags "-s -w -X github.com/DanielTso/forge/cmd.version=v0.14.0" -o /tmp/forge-vhs/forge .
#   docker run --rm -v "$PWD:/vhs" -v "/tmp/forge-vhs/forge:/usr/local/bin/forge:ro" ghcr.io/charmbracelet/vhs docs/demo.tape

Output docs/demo.gif

Set Shell "bash"
Set FontSize 16
Set Width 1080
Set Height 770
Set Padding 20
Set Framerate 24
Set TypingSpeed 45ms
Set Theme "Catppuccin Mocha"
Set WindowBar Colorful
Set BorderRadius 10

Hide
Type "export PS1='$ '"
Enter
Type "rm -rf /tmp/forge-demo && mkdir -p /tmp/forge-demo && cd /tmp/forge-demo"
Enter
Type "git config --global user.name 'Daniel' && git config --global user.email 'daniel@example.com'"
Enter
Type "clear"
Enter
Show

Sleep 500ms
Type "forge --version"
Enter
Sleep 1s

Type "forge list"
Enter
Sleep 2.5s

Type "clear"
Enter

Type "forge new hello-cli -t go-cli -m github.com/me/hello-cli --no-git"
Enter
Sleep 2s

Type "cd hello-cli && forge doctor"
Enter
Sleep 2.5s

Type "forge add -i"
Enter
Sleep 1.2s
Type "all"
Enter
Sleep 1.8s

Type "forge upgrade --dry-run"
Enter
Sleep 2.5s
