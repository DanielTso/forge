# Demo reel for Linux (bash): runs the project from this checkout.
# Normally recorded on a GitHub runner by .github/workflows/demo.yml.
# Re-record locally from the repo root with:
#   vhs docs/demo/linux.tape
# The .txt output is scratch: the workflow reads it to check the reel, so keep it out of git.

Output docs/demo/linux.gif
# Plain-text copy of every frame: demo.yml checks it to fail a reel that shows an error.
Output docs/demo/linux.txt

Set Shell "bash"
Source docs/demo/settings.tape

Hide
Type "PS1='$ '"
Enter
Type "clear"
Enter
Show

Source docs/demo/body.tape
