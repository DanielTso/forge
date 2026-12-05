variable "name" {
  description = "Who to greet."
  type        = string
  default     = "world"

  validation {
    condition     = length(trimspace(var.name)) > 0
    error_message = "name must not be empty."
  }
}
