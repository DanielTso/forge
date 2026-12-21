# Demo reel for Windows (PowerShell): runs the project from this checkout.
# Normally recorded on a GitHub runner by .github/workflows/demo.yml.
# Re-record locally from the repo root with:
#   vhs docs/demo/windows.tape
# The .txt output is scratch: the workflow reads it to check the reel, so keep it out of git.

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
Type "clear"
Enter
Show

Source docs/demo/body.tape
