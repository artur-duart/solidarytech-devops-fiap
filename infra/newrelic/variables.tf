variable "newrelic_account_id" {
  description = "Número da conta no New Relic. Informe via TF_VAR_newrelic_account_id."
  type        = number
}

variable "newrelic_api_key" {
  description = "Chave de usuário do New Relic (NRAK). Informe via TF_VAR_newrelic_api_key."
  type        = string
  sensitive   = true

  validation {
    condition     = startswith(var.newrelic_api_key, "NRAK-")
    error_message = "newrelic_api_key deve ser uma chave do tipo User, que começa com NRAK-."
  }
}

variable "discord_webhook_geral" {
  description = "Webhook do canal geral do Discord. Informe via TF_VAR_discord_webhook_geral."
  type        = string
  sensitive   = true

  validation {
    condition     = can(regex("^https://[^/]+/api/webhooks/.+$", var.discord_webhook_geral))
    error_message = "discord_webhook_geral deve ser a URL completa de um webhook do Discord."
  }
}

variable "runbook_url" {
  description = "Runbook aberto a partir dos alertas."
  type        = string
  default     = "https://github.com/artur-duart/solidarytech-devops-fiap/blob/main/runbooks/anomalias-aiops.md"
}
