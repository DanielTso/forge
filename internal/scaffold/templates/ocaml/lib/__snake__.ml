let version = "0.1.0"

let greet name =
  if String.trim name = "" then "Hello, world!"
  else Printf.sprintf "Hello, %s!" name
