# Demo reel for macOS (zsh): install forge with Homebrew, then make and run a project.
# Normally recorded on a GitHub runner by .github/workflows/demo.yml.
# Re-record locally from the repo root with:
#   vhs docs/demo/macos.tape
# The install step really installs forge on this machine (needs Homebrew).

Output docs/demo/macos.gif
# Plain-text copy of every frame: demo.yml checks it to fail a reel that shows an error.
Output docs/demo/macos.txt

Set Shell "zsh"
Source docs/demo/settings.tape
# Wait for a line that is only the prompt: Homebrew's progress lines also end in "%".
Set WaitPattern /^%$/

Hide
# %% is a literal % in a zsh prompt.
Type "PROMPT='%% '"
Enter
Type 'cd "$(mktemp -d)"'
Enter
Type "export HOMEBREW_NO_AUTO_UPDATE=1 HOMEBREW_NO_ENV_HINTS=1"
Enter
Type "clear"
Enter
Wait
Show

Type "brew tap DanielTso/forge https://github.com/DanielTso/forge"
Enter
Wait
Type "brew install --cask DanielTso/forge/forge"
Enter
# Homebrew 7 asks once before it loads a cask from a third-party tap; it reads a single key.
Wait+Screen /\[y\/n\]/
Sleep 1.5s
Type "y"
Wait
Sleep 2s

Source docs/demo/body.tape
