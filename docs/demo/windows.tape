# Demo reel for Windows (PowerShell): install forge with Scoop, then make and run a project.
# Normally recorded on a GitHub runner by .github/workflows/demo.yml.
# Re-record locally from the repo root with:
#   vhs docs/demo/windows.tape
# The install step really installs forge on this machine (needs Scoop).
# Once winget-pkgs#498190 merges, show `winget install DanielTso.forge` instead of the two Scoop lines.

Output docs/demo/windows.gif
# Plain-text copy of every frame: demo.yml checks it to fail a reel that shows an error.
Output docs/demo/windows.txt

Set Shell "pwsh"
Source docs/demo/settings.tape

Hide
Type "function prompt { 'PS> ' }"
Enter
# PSReadLine's grey inline suggestions would otherwise show up while commands are typed.
Type "Set-PSReadLineOption -PredictionSource None"
Enter
Type `Set-Location (New-Item -ItemType Directory (Join-Path $env:TEMP ([guid]::NewGuid().ToString())))`
Enter
Type "clear"
Enter
Show

Type "scoop bucket add forge https://github.com/DanielTso/forge"
Enter
Wait
Type "scoop install forge/forge"
Enter
Wait
Sleep 2s

Source docs/demo/body.tape
