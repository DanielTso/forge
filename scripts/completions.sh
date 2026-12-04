#!/usr/bin/env sh
set -eu

rm -rf completions
mkdir -p completions

for sh in bash zsh fish; do
  go run . completion "$sh" > "completions/forge.$sh"
done
