# The module's logic. Real modules declare resources here (and the providers they need in
# versions.tf); this starter only computes a value so it plans and tests without any cloud account.
locals {
  greeting = "Hello, ${var.name}!"
}
