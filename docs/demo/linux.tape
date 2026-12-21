# Demo reel for Linux (bash): install forge from the .deb, then make and run a project.
# Normally recorded on a GitHub runner by .github/workflows/demo.yml.
# Re-record locally from the repo root with:
#   vhs docs/demo/linux.tape
# The install step really installs forge on this machine (needs sudo and apt).

Output docs/demo/linux.gif

Set Shell "bash"
Source docs/demo/settings.tape

Hide
Type "PS1='$ '"
Enter
Type 'cd "$(mktemp -d)"'
Enter
# Download and verify the .deb off camera, as the README does.
Type 'U=https://github.com/DanielTso/forge/releases/latest/download; F=forge_linux_amd64.deb'
Enter
Type 'curl -fsSLO "$U/$F" && curl -fsSLO "$U/checksums.txt" && grep " $F\$" checksums.txt | sha256sum -c -'
Enter
Wait
Type "clear"
Enter
Show

Type "sudo apt install -y ./forge_linux_amd64.deb"
Enter
Wait
Sleep 1s

Source docs/demo/body.tape
