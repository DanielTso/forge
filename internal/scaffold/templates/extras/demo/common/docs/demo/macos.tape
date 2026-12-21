# Demo reel for macOS (zsh): runs the project from this checkout.
# Normally recorded on a GitHub runner by .github/workflows/demo.yml.
# Re-record locally from the repo root with:
#   vhs docs/demo/macos.tape
# The .txt output is scratch: the workflow reads it to check the reel, so keep it out of git.

Output docs/demo/macos.gif
# Plain-text copy of every frame: demo.yml checks it to fail a reel that shows an error.
Output docs/demo/macos.txt

Set Shell "zsh"
Source docs/demo/settings.tape

Hide
# %% is a literal % in a zsh prompt.
Type "PROMPT='%% '"
Enter
Type "clear"
Enter
Show

Source docs/demo/body.tape
