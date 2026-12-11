# Runbook: consumo acelerado do error budget

Use este runbook quando chegar um alerta `SLODisponibilidade*`, `SLOLatencia*` ou `SLOFrescorRecibo*`. As definições dos SLOs e a política de error budget estão em `docs/sre/slos.md`.

## 1. Entender o alerta

| Sufixo do alerta | Nível | Prazo para agir |
|---|---|---|
| `QueimaRapida` | N1, emergência | Imediato; o orçamento do mês acaba em cerca de 2 dias nesse ritmo |
| `QueimaMedia` | N2, crítico | Na primeira hora; o orçamento acaba em cerca de 5 dias |
| `QueimaLenta` | N3, aviso | No mesmo dia útil; o orçamento acaba antes do fim da janela de 30 dias |

1. Reconheça o incidente no PagerDuty (N1) ou responda no Discord que assumiu (N2 e N3).
2. Abra o painel **SolidaryTech · SRE (SLOs e Error Budget)** e confira o burn rate e o orçamento restante do SLO afetado.
3. Abra o painel **SolidaryTech · Visão Geral (Golden Signals)** para ver tráfego, erros, latência e saturação no mesmo intervalo.

## 2. Diagnóstico por SLO

### Disponibilidade das doações (`SLODisponibilidade*`)

```bash
kubectl get pods -n solidarytech -l app=donation-service
kubectl logs -n solidarytech deploy/donation-service --since=15m | grep -i error
kubectl get events -n solidarytech --sort-by=.lastTimestamp | tail -20
kubectl get applications -n argocd donation-service
```

| Sinal | Causa provável | Mitigação |
|---|---|---|
| Erros logo após um deploy | Versão nova com defeito | Reverter o commit da imagem em `gitops/base/donation-service`; o ArgoCD sincroniza a versão anterior |
| `connection refused` ou timeout no banco | RDS indisponível ou pool esgotado | Conferir o RDS no console e as métricas de pool `db_sql_connection_open` e `db_sql_connection_wait_total`; reiniciar o deployment se o pool estiver travado |
| Pods em `CrashLoopBackOff` ou `OOMKilled` | Falta de memória ou configuração inválida | `kubectl describe pod`; ajustar limites ou o ConfigMap pelo Git |
| Erros 5xx só na publicação do evento | Permissão IRSA ou fila SQS | Conferir `donation_events_publish_failures_total` e a role `solidarytech-donation` |

### Latência das doações (`SLOLatencia*`)

```bash
kubectl top pods -n solidarytech -l app=donation-service
kubectl get hpa -n solidarytech donation-service
```

| Sinal | Causa provável | Mitigação |
|---|---|---|
| CPU próxima do limite e HPA no máximo | Pico de tráfego, por exemplo campanha | Aumentar `maxReplicas` no HPA pelo Git |
| Span de SQL lento no trace do New Relic | Consulta ou banco sobrecarregado | Ver o trace distribuído no New Relic e as métricas do RDS |
| Span `donation-events publish` lento | Latência da API do SQS | Verificar o status da AWS na região |

### Frescor do recibo (`SLOFrescorRecibo*`)

```bash
kubectl get pods -n solidarytech -l app=donation-worker
kubectl logs -n solidarytech deploy/donation-worker --since=15m
aws sqs get-queue-attributes --queue-url "$(aws sqs get-queue-url --queue-name solidarytech-donation-events --query QueueUrl --output text)" \
  --attribute-names ApproximateNumberOfMessages ApproximateAgeOfOldestMessage
```

| Sinal | Causa provável | Mitigação |
|---|---|---|
| Fila crescendo e worker sem logs | Worker parado ou sem permissão | Reiniciar o deployment; conferir a role `solidarytech-worker` |
| Falhas em `donation_events_processing_failures_total` | Eventos ilegíveis | Conferir a DLQ; eventos ilegíveis vão para ela após 5 tentativas |
| Worker saudável, mas fila grande | Volume acima da capacidade | Aumentar as réplicas do worker pelo Git |

## 3. Encerramento

1. Confirme que o burn rate da janela curta voltou para menos de 1 no painel de SRE; o alerta se resolve sozinho logo depois.
2. Registre no incidente o horário de início do impacto, do alerta, do reconhecimento e da recuperação, que alimentam o MTTD, o MTTA e o MTTR.
3. Anote o orçamento restante após o incidente e aplique a faixa correspondente da política de error budget.
4. Para incidentes N1 e N2, escreva o relatório pós-incidente sem atribuição de culpa em até cinco dias úteis.
