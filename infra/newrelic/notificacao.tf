locals {
  discord_partes = regex("^(https://[^/]+/)(.+)$", var.discord_webhook_geral)

  discord_payload = <<-EOT
    {
      "username": "New Relic AIOps",
      "embeds": [
        {
          "title": {{ json issueTitle }},
          "url": {{ json issuePageUrl }},
          "description": "{{#each accumulations.conditionName}}{{this}}{{#unless @last}} | {{/unless}}{{/each}}",
          "fields": [
            { "name": "Estado", "value": "{{ state }}", "inline": true },
            { "name": "Prioridade", "value": "{{ priority }}", "inline": true },
            { "name": "Incidentes correlacionados", "value": "{{ totalIncidents }}", "inline": true }
          ]
        }
      ]
    }
  EOT
}

resource "newrelic_notification_destination" "discord" {
  name = "Discord SolidaryTech"
  type = "WEBHOOK"

  secure_url {
    prefix        = local.discord_partes[0]
    secure_suffix = local.discord_partes[1]
  }

  property {
    key   = "source"
    value = "terraform"
  }
}

resource "newrelic_notification_channel" "discord" {
  name           = "Discord geral AIOps"
  type           = "WEBHOOK"
  destination_id = newrelic_notification_destination.discord.id
  product        = "IINT"

  property {
    key   = "payload"
    value = local.discord_payload
    label = "Payload Template"
  }
}

resource "newrelic_workflow" "aiops" {
  name                  = "SolidaryTech AIOps para o Discord"
  muting_rules_handling = "DONT_NOTIFY_FULLY_MUTED_ISSUES"

  issues_filter {
    name = "politica-aiops"
    type = "FILTER"

    predicate {
      attribute = "labels.policyIds"
      operator  = "EXACTLY_MATCHES"
      values    = [newrelic_alert_policy.aiops.id]
    }
  }

  destination {
    channel_id            = newrelic_notification_channel.discord.id
    notification_triggers = ["ACTIVATED", "CLOSED"]
  }
}
