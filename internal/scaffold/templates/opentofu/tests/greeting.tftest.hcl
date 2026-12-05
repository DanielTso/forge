run "default_greeting" {
  command = plan

  assert {
    condition     = output.greeting == "Hello, world!"
    error_message = "unexpected default greeting: ${output.greeting}"
  }
}

run "custom_name" {
  command = plan

  variables {
    name = "Ada"
  }

  assert {
    condition     = output.greeting == "Hello, Ada!"
    error_message = "unexpected greeting: ${output.greeting}"
  }
}

run "empty_name_rejected" {
  command = plan

  variables {
    name = " "
  }

  expect_failures = [var.name]
}
