# Demo reel for macOS (zsh): install forge with Homebrew, then make and run a project.
# Normally recorded on a GitHub runner by .github/workflows/demo.yml.
# Re-record locally from the repo root with:
#   vhs docs/demo/macos.tape
# The install step really installs forge on this machine (needs Homebrew).

Output docs/demo/macos.gif

Set Shell "zsh"
Source docs/demo/settings.tape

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
Show

Type "brew tap DanielTso/forge https://github.com/DanielTso/forge"
Enter
Wait
Type "brew install --cask DanielTso/forge/forge"
Enter
Wait
Sleep 2s

Source docs/demo/body.tape
