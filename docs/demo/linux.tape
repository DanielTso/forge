# Demo reel for Linux (bash): install forge from the .deb, then make and run a project.
# Normally recorded on a GitHub runner by .github/workflows/demo.yml.
# Re-record locally from the repo root with:
#   vhs docs/demo/linux.tape
# The install step really installs forge on this machine (needs sudo and apt).

Output docs/demo/linux.gif
# Plain-text copy of every frame: demo.yml checks it to fail a reel that shows an error.
Output docs/demo/linux.txt

Set Shell "bash"
Source docs/demo/settings.tape
# Wait for bash's own prompt only: apt's progress lines end in "%", which the shared pattern accepts,
# so a plain Wait returned mid-install and the next commands were typed into apt.
Set WaitPattern /\$$/

Hide
Type "PS1='$ '"
Enter
Type 'cd "$(mktemp -d)"'
Enter
# Let apt's _apt user read the .deb, and keep debconf from printing frontend warnings.
Type "chmod a+rx . && echo 'debconf debconf/frontend select Noninteractive' | sudo debconf-set-selections"
Enter
Wait
# Download and verify the .deb off camera, as the README does.
Type 'U=https://github.com/DanielTso/forge/releases/latest/download; F=forge_linux_amd64.deb'
Enter
Type 'curl -fsSLO "$U/$F" && curl -fsSLO "$U/checksums.txt" && grep " $F\$" checksums.txt | sha256sum -c -'
Enter
Wait
Type "clear"
Enter
Wait
Show

Type "sudo apt install -y ./forge_linux_amd64.deb"
Enter
Wait
Sleep 2s

Source docs/demo/body.tape
