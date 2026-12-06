import std/[os, strutils]

const version* = "0.1.0"
  ## The package version.

proc greet*(name: string): string =
  ## Greets `name`, or the world when `name` is blank.
  if name.strip.len == 0:
    "Hello, world!"
  else:
    "Hello, " & name & "!"

when isMainModule:
  let args = commandLineParams()
  echo greet(if args.len > 0: args[0] else: "")
