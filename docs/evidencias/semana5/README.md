# Evidências da Semana 5 (SRE) e do teste de carga

Capturas feitas em 12/12/2026, no cluster de produção, logo após as três rodadas do teste de carga de 11/12 (23:15 às 01:51 UTC, ou 20:15 às 22:51 no horário de Brasília, que é o fuso exibido nos painéis).

| Arquivo | O que comprova |
|---|---|
| `01-cluster-gitops-synced-healthy.png` | As 11 Applications do Argo CD sincronizadas e saudáveis, os pods sem reinícios e o HPA e o PDB do donation-service e do volunteer-service |
| `02-grafana-sre-slos-error-budget.png` | Painel de SLOs: SLI de 30 dias contra o objetivo, error budget restante em % e em minutos, burn rate com as faixas de alerta 1, 6 e 14,4 |
| `03-grafana-golden-signals-tres-rodadas.png` | Tráfego, erros, latência e saturação nas três rodadas; a latência do volunteer-service sobe na segunda rodada e desaparece na terceira |
| `04-grafana-cpu-memoria-por-pod-tres-rodadas.png` | Consumo de CPU e memória por pod: o pico da primeira rodada (lista de doações sem paginação), o da segunda (volunteer-service) e a terceira rodada, já corrigida |
| `05-prometheus-alertas-burn-rate.png` | Os nove alertas de burn rate (três SLOs em três velocidades) carregados no Prometheus e inativos com o sistema saudável |
| `06-prometheus-regras-slo-saudaveis.png` | As regras de gravação do SLO de disponibilidade avaliadas a cada 30 s, todas com saúde OK |
| `07-alertmanager-roteamento-e-inibicao.png` | Configuração ativa do Alertmanager: roteamento por nível (PagerDuty para N1, Discord para N2 e N3), regras de inibição por incidente e segredos lidos de arquivo, sem valores expostos |

Os números das três rodadas estão em `outros/evidencias/carga-rightsizing-dia1-final.txt`.
