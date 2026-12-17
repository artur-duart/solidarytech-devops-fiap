#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SECRETS_FILE="${SOLIDARYTECH_SECRETS:-$HOME/.solidarytech-secrets.env}"

die() { printf '\nERRO: %s\n' "$*" >&2; exit 1; }

[ $# -gt 0 ] || die "informe o comando do Terraform, por exemplo: bash scripts/aiops.sh apply"
[ -f "$SECRETS_FILE" ] || die "$SECRETS_FILE nao existe. Copie scripts/secrets.env.example para la e preencha."
. "$SECRETS_FILE"
for v in NEW_RELIC_API_KEY NEW_RELIC_ACCOUNT_ID DISCORD_WEBHOOK_GERAL; do
  [ -n "${!v:-}" ] || die "$v esta vazio em $SECRETS_FILE"
done

export TF_VAR_newrelic_api_key="$NEW_RELIC_API_KEY"
export TF_VAR_newrelic_account_id="$NEW_RELIC_ACCOUNT_ID"
export TF_VAR_discord_webhook_geral="$DISCORD_WEBHOOK_GERAL"

terraform -chdir="$REPO_ROOT/infra/newrelic" "$@"
