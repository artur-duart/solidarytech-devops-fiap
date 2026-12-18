# Evidências da Semana 6: rightsizing e AIOps

Capturas do dia de cluster de 18/12/2026 (horários em UTC).

| Arquivo | O que mostra |
|---|---|
| `01-cluster-tres-t3-medium.png` | Três nós `t3.medium` com até 110 pods cada (*prefix delegation*), as 11 Applications do Argo CD sincronizadas e saudáveis, e o HPA nas réplicas mínimas |
| `02-grafana-golden-signals-campanha.png` | Teste de carga de campanha depois do rightsizing: pico de 60 req/s, zero erros e p95 da doação em 4,9 ms |
| `03-grafana-cpu-memoria-por-pod-campanha.png` | Consumo de CPU e memória de cada pod contra os novos requests e limits |
| `04-newrelic-p95-doacoes-tres-degraus.png` | p95 do registro de doação no New Relic durante a degradação progressiva: 5 ms, 67 ms, 225 ms e 681 ms |
| `05-newrelic-incidentes-abertos-por-condicao.png` | Momento em que cada condição abriu incidente: a anomalia às 02:14 e o limite fixo às 02:28 |
| `06-grafana-golden-signals-degradacao.png` | Mesma degradação vista no Grafana: latência sobe, erros continuam em zero, conexões do pool passam a ficar ocupadas |
| `07-grafana-sre-durante-degradacao.png` | Burn rate do SLO de latência durante a degradação. O orçamento aparece esgotado porque o Prometheus do ambiente só guarda as horas do dia (explicado no post-mortem) |

Documentos relacionados: [rightsizing](../../finops/rightsizing.md), [detecção de anomalias](../../aiops/deteccao-de-anomalias.md) e [post-mortem do exercício](../../sre/post-mortems/2026-12-18-bloqueio-tabela-doacoes.md).
