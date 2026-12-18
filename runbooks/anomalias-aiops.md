# Runbook: anomalias detectadas pelo New Relic

Use este runbook quando chegar ao Discord um aviso da política **SolidaryTech AIOps**. As condições estão descritas em [`docs/aiops/deteccao-de-anomalias.md`](../docs/aiops/deteccao-de-anomalias.md).

Uma anomalia indica que algo mudou em relação ao normal, mas não necessariamente que o doador foi prejudicado. Comece pela triagem: o objetivo é decidir em até 10 minutos se há um incidente.

## 1. Triagem

1. Responda no Discord que assumiu a investigação.
2. Abra o issue pelo link da notificação. O campo **Incidentes correlacionados** mostra quantos alertas foram agrupados. Mais de um alerta ao mesmo tempo indica um problema real, e não ruído estatístico.
3. Abra o painel **SolidaryTech · SRE (SLOs e Error Budget)** no Grafana e responda:

| Pergunta | Se sim | Se não |
|---|---|---|
| Algum alerta de SLO está ativo? | siga o [runbook de error budget](error-budget.md); severidade pelo nível do alerta | continue a triagem |
| O SLI está abaixo do objetivo nos últimos 15 minutos? | abra um SEV2 | trate como SEV3 |
| Houve deploy nos últimos 30 minutos? | reverta pelo Git antes de investigar | procure a causa abaixo |

```bash
kubectl get applications -n argocd
kubectl rollout history deploy/donation-service -n solidarytech
```

## 2. Latência das doações

A causa mais comum de lentidão nas doações com CPU normal é o banco de dados.

```bash
kubectl top pods -n solidarytech -l app=donation-service
kubectl get hpa -n solidarytech donation-service
```

Para inspecionar o banco, abra um pod temporário com o cliente do PostgreSQL. O comando usa o Secret existente, e a senha não aparece no terminal:

```bash
kubectl run psql-diagnostico -n solidarytech --rm -it --restart=Never \
  --image=postgres:17.10-alpine \
  --overrides='{"spec":{"containers":[{"name":"psql-diagnostico","image":"postgres:17.10-alpine","stdin":true,"tty":true,"command":["sh","-c","psql \"$DATABASE_URL\""],"envFrom":[{"secretRef":{"name":"donation-secret"}}]}]}}'
```

Dentro do `psql`, a consulta abaixo lista quem está esperando e quem está bloqueando:

```sql
SELECT pid, application_name, state, wait_event_type, now() - query_start AS duracao,
       pg_blocking_pids(pid) AS bloqueado_por, left(query, 80) AS consulta
FROM pg_stat_activity
WHERE datname = current_database() AND pid <> pg_backend_pid()
ORDER BY duracao DESC;
```

| Sinal | Causa provável | Mitigação |
|---|---|---|
| Várias sessões com `wait_event_type = Lock` e o mesmo `bloqueado_por` | Uma rotina ou migração travando a tabela `donations` | Identificar a origem pelo `application_name`; se não for essencial, `SELECT pg_terminate_backend(<pid>);` |
| Nenhum bloqueio, consultas lentas | Banco sem CPU ou sem créditos | Métricas do RDS no CloudWatch (`CPUUtilization`, `CPUCreditBalance`) |
| CPU dos pods alta e HPA no máximo | Pico de tráfego | Aumentar `maxReplicas` pelo Git |

## 3. Erros nas doações

Siga a seção de disponibilidade do [runbook de error budget](error-budget.md). Uma anomalia de erros sem alerta de SLO costuma indicar poucos erros em um período de pouco tráfego. Confira os logs mesmo assim:

```bash
kubectl logs -n solidarytech deploy/donation-service --since=15m | grep -i error
```

## 4. Queda no volume de doações

Este aviso é o mais difícil de interpretar, porque a plataforma pode estar saudável e mesmo assim não receber doações.

| Pergunta | Como verificar |
|---|---|
| O ALB está recebendo tráfego? | métrica `RequestCount` do load balancer no CloudWatch |
| O Ingress e os pods estão prontos? | `kubectl get ingress,pods -n solidarytech` |
| A queda é esperada? | fim de campanha, madrugada, feriado |
| Uma ONG parceira mudou o site ou a integração? | contato com a ONG |

Se nada estiver quebrado do lado da SolidaryTech, registre como SEV3 e avise a área de relacionamento com as ONGs.

## 5. Atraso dos recibos

Siga a seção de frescor do recibo do [runbook de error budget](error-budget.md). Comece pela idade da mensagem mais antiga na fila SQS.

## 6. Encerramento

1. Confirme no New Relic que o issue foi fechado. As condições fecham sozinhas quando o sinal volta ao normal.
2. Se houve impacto (SEV1 ou SEV2), abra o post-mortem a partir do [modelo](../docs/sre/modelo-post-mortem.md).
3. Se o aviso foi ruído, registre no canal o motivo. Três avisos falsos da mesma condição em um mês indicam que a sensibilidade dela deve ser revista em [`infra/newrelic/anomalias.tf`](../infra/newrelic/anomalias.tf).
