# QuantumHPC Production - Global Variables

variable "domain_name" {
  description = "Primary domain name"
  type        = string
  default     = "quantumhpc.io"
}

variable "primary_api_endpoint" {
  description = "Primary region API endpoint (will be updated after deployment)"
  type        = string
  default     = "api-primary.quantumhpc.io"
}

variable "secondary_api_endpoint" {
  description = "Secondary region API endpoint (will be updated after deployment)"
  type        = string
  default     = "api-secondary.quantumhpc.io"
}
