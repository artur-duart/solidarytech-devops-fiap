locals {
  doacoes = "service.name = 'donation-service' AND http.route = '/donations' AND http.request.method = 'POST'"

  anomalias = {
    latencia_doacoes = {
      nome      = "Anomalia: latencia do registro de doacoes"
      descricao = "O p95 do POST /donations subiu acima do comportamento aprendido."
      query     = "SELECT percentile(http.server.request.duration, 95) * 1000 FROM Metric WHERE ${local.doacoes}"
      direcao   = "UPPER_ONLY"
      desvios   = 3
      duracao   = 180
    }
    erros_doacoes = {
      nome      = "Anomalia: erros no registro de doacoes"
      descricao = "A proporcao de respostas 5xx no POST /donations saiu do comportamento aprendido."
      query     = "SELECT percentage(count(http.server.request.duration), WHERE http.response.status_code >= 500) FROM Metric WHERE ${local.doacoes}"
      direcao   = "UPPER_ONLY"
      desvios   = 3
      duracao   = 180
    }
    volume_doacoes = {
      nome      = "Anomalia: queda no volume de doacoes"
      descricao = "Chegam menos doacoes do que o esperado, mesmo que nenhum erro tenha sido registrado."
      query     = "SELECT rate(count(http.server.request.duration), 1 minute) FROM Metric WHERE ${local.doacoes}"
      direcao   = "LOWER_ONLY"
      desvios   = 4
      duracao   = 300
    }
    atraso_recibos = {
      nome      = "Anomalia: atraso na emissao de recibos"
      descricao = "O tempo entre a doacao e o recibo, medido no donation-worker, subiu acima do comportamento aprendido."
      query     = "SELECT percentile(donation.receipt.lag, 95) FROM Metric WHERE service.name = 'donation-worker'"
      direcao   = "UPPER_ONLY"
      desvios   = 3
      duracao   = 180
    }
    latencia_apoio = {
      nome      = "Anomalia: latencia dos servicos de apoio"
      descricao = "O p95 do ngo-service ou do volunteer-service subiu acima do comportamento aprendido."
      query     = "SELECT percentile(http.server.request.duration, 95) * 1000 FROM Metric WHERE service.name IN ('ngo-service', 'volunteer-service') FACET service.name"
      direcao   = "UPPER_ONLY"
      desvios   = 3
      duracao   = 300
    }
  }
}

resource "newrelic_alert_policy" "aiops" {
  name                = "SolidaryTech AIOps"
  incident_preference = "PER_CONDITION_AND_TARGET"
}

resource "newrelic_nrql_alert_condition" "anomalia" {
  for_each = local.anomalias

  policy_id   = newrelic_alert_policy.aiops.id
  type        = "baseline"
  name        = each.value.nome
  description = each.value.descricao
  runbook_url = var.runbook_url

  baseline_direction = each.value.direcao
  signal_seasonality = "NEW_RELIC_CALCULATION"

  aggregation_method = "event_flow"
  aggregation_window = 60
  aggregation_delay  = 60
  fill_option        = "none"

  expiration_duration            = 600
  open_violation_on_expiration   = false
  close_violations_on_expiration = true
  violation_time_limit_seconds   = 14400

  nrql {
    query = each.value.query
  }

  critical {
    operator              = "above"
    threshold             = each.value.desvios
    threshold_duration    = each.value.duracao
    threshold_occurrences = "all"
  }
}

resource "newrelic_nrql_alert_condition" "latencia_limite_fixo" {
  policy_id   = newrelic_alert_policy.aiops.id
  type        = "static"
  name        = "Limite fixo: latencia de doacoes acima do SLO"
  description = "Referencia para comparar o tempo de deteccao com a condicao de anomalia."
  runbook_url = var.runbook_url

  aggregation_method = "event_flow"
  aggregation_window = 60
  aggregation_delay  = 60
  fill_option        = "none"

  expiration_duration            = 600
  open_violation_on_expiration   = false
  close_violations_on_expiration = true
  violation_time_limit_seconds   = 14400

  nrql {
    query = local.anomalias.latencia_doacoes.query
  }

  critical {
    operator              = "above"
    threshold             = 250
    threshold_duration    = 180
    threshold_occurrences = "all"
  }
}
