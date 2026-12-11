# SLIs, SLOs, SLA e política de error budget

Este documento define como a SolidaryTech mede a confiabilidade da plataforma, quanto de falha aceita por mês e o que muda na rotina do time quando esse limite é consumido. As definições valem para o ambiente de produção no EKS e são implementadas como código em `gitops/base/observability/prometheusrule-slo.yaml`, com testes automatizados em `tests/slo/rules_test.yaml`.

## 1. Jornada crítica escolhida

A plataforma tem três serviços de API e um processador assíncrono, mas nem toda funcionalidade tem o mesmo peso para a missão da ONG. A jornada que sustenta a operação é a **doação**: o doador envia o valor pelo `donation-service`, a doação é gravada no banco e um evento segue pela fila SQS até o `donation-worker`, que emite o recibo.

Por isso os SLOs cobrem as duas metades dessa jornada:

| Etapa | Onde acontece | O que o doador percebe |
|---|---|---|
| Registro da doação | `POST /donations` no `donation-service` | Se a doação foi aceita e quanto tempo a tela demorou |
| Emissão do recibo | `donation-worker`, consumindo a fila SQS | Quanto tempo depois da doação o recibo foi emitido |

A segunda etapa existe porque, na Fase 4, a parte assíncrona ficou fora do mapa de serviços. Aqui ela tem SLO próprio: uma fila parada não gera erro HTTP, então só um indicador de frescor revela o problema.

O cadastro de ONGs e de voluntários continua monitorado pelos golden signals no Grafana e no New Relic, mas não tem SLO formal. São fluxos administrativos de baixo volume, em que uma falha curta não impede a arrecadação.

## 2. Indicadores (SLIs)

Todos os SLIs são razões entre eventos bons e eventos válidos, calculados pelo Prometheus a partir das métricas OpenTelemetry dos próprios serviços.

| SLI | Evento válido | Evento bom | Fonte |
|---|---|---|---|
| Disponibilidade das doações | Toda requisição `POST /donations` | Resposta sem código 5xx | `http_server_request_duration_seconds_count` |
| Latência das doações | Toda requisição `POST /donations` | Resposta em até 250 ms | `http_server_request_duration_seconds_bucket{le="0.25"}` |
| Frescor do recibo | Todo evento processado pelo worker | Recibo emitido em até 60 s após a doação | `donation_receipt_lag_seconds_bucket{le="60.0"}` |

Respostas 4xx não consomem orçamento, porque representam erro de quem chamou (dados inválidos, ONG inexistente) e não falha da plataforma. A latência é medida no servidor, o que exclui a rede do doador, fator que a SolidaryTech não controla.

## 3. Objetivos (SLOs)

A janela de conformidade é móvel, de 30 dias.

| SLO | Objetivo | Error budget em 30 dias |
|---|---|---|
| Disponibilidade das doações | 99,9% | 0,1% das requisições, equivalente a 43,2 minutos de indisponibilidade total |
| Latência das doações | 99% em até 250 ms | 1% das requisições pode passar de 250 ms |
| Frescor do recibo | 99% em até 60 s | 1% dos recibos pode atrasar mais de 60 s |

O objetivo de disponibilidade é mais rígido que os outros dois porque uma doação recusada costuma ser uma doação perdida: o doador raramente tenta de novo. Já uma resposta lenta ou um recibo atrasado incomodam, mas não fazem a ONG perder o dinheiro.

## 4. Acordo de nível de serviço (SLA)

O SLA é o compromisso comunicado às ONGs parceiras. Ele é propositalmente mais folgado que o SLO, para que o time perceba e corrija o problema antes de descumprir o que foi prometido.

| Compromisso | Valor | Medição |
|---|---|---|
| Disponibilidade mensal do registro de doações | 99,5% | Mês civil, mesmo SLI do SLO |
| Emissão do recibo | 95% em até 5 minutos | Mês civil |
| Comunicação de incidente que afete doações | Em até 30 minutos do início | Registro no status do incidente |

Como a SolidaryTech é uma ONG e os parceiros não pagam pelo serviço, o descumprimento do SLA não gera multa. A consequência é de transparência: a plataforma publica o relatório do incidente, com causa, impacto e ações corretivas, em até cinco dias úteis.

## 5. Como os alertas consomem o error budget

Os alertas não disparam por limiar fixo de erro, e sim pela velocidade com que o orçamento é consumido (burn rate). Um burn rate de 1 gasta exatamente o orçamento do mês em 30 dias. A estratégia segue o modelo de múltiplas janelas e múltiplas taxas do Google SRE Workbook: a janela longa confirma que o problema é relevante e a janela curta garante que ele ainda está acontecendo, o que faz o alerta se encerrar logo após a recuperação.

| Alerta | Burn rate | Janelas | Orçamento consumido | Nível | Destino |
|---|---|---|---|---|---|
| Queima rápida | 14,4 | 1 h e 5 min | 2% em 1 hora | N1, emergência | PagerDuty e Discord de emergência |
| Queima média | 6 | 6 h e 30 min | 5% em 6 horas | N2, crítico | Discord |
| Queima lenta | 1 | 3 dias e 6 h | 10% em 3 dias | N3, aviso | Discord |

Os níveis repetem a escala de criticidade usada na Fase 4. Quando um incidente aciona mais de um alerta ao mesmo tempo, o Alertmanager mantém apenas o de maior gravidade: cada alerta de SLO carrega o rótulo `incident`, e as regras de inibição fazem a emergência silenciar o crítico e o aviso, e o crítico silenciar o aviso. Assim o plantonista recebe uma única notificação por incidente.

## 6. Política de error budget

A política define o que o time faz conforme o orçamento restante no painel **SolidaryTech · SRE (SLOs e Error Budget)** do Grafana.

| Orçamento restante | Situação | O que o time faz |
|---|---|---|
| Acima de 50% | Saudável | Entregas seguem o ritmo normal, incluindo experimentos e mudanças de infraestrutura |
| Entre 25% e 50% | Atenção | Toda mudança em produção precisa de plano de rollback testado; o time revisa os incidentes do período |
| Abaixo de 25% | Risco | Somente correções e melhorias de confiabilidade entram em produção |
| Esgotado | Congelamento | Novas funcionalidades ficam congeladas até o SLI voltar ao objetivo na janela de 30 dias; o próximo ciclo prioriza as causas dos incidentes |

Duas exceções valem em qualquer faixa: correções de segurança sempre podem ser implantadas, e um incidente causado por dependência externa (por exemplo, indisponibilidade regional da AWS) é registrado, mas não dispara o congelamento.

## 7. MTTR e indicadores de incidente

O tempo médio de recuperação (MTTR) é medido do disparo do primeiro alerta até o alerta ser resolvido, usando os horários registrados pelo Alertmanager e pelo PagerDuty. Junto dele o time acompanha:

| Indicador | Definição |
|---|---|
| MTTD (detecção) | Do início do impacto, visto no SLI, até o primeiro alerta |
| MTTA (reconhecimento) | Do alerta até o plantonista reconhecer o incidente no PagerDuty |
| MTTR (recuperação) | Do alerta até o SLI voltar ao normal e o alerta ser resolvido |

A meta para incidentes de nível N1 é MTTR abaixo de 30 minutos. Esse valor cabe no orçamento de disponibilidade: um único incidente de 30 minutos com indisponibilidade total consome cerca de 70% dos 43,2 minutos do mês, o que já leva a política para a faixa de risco. Por isso o projeto investe em recuperação automática, para que a maior parte dos incidentes se resolva antes de exigir uma pessoa.

## 8. Onde cada parte está implementada

| Item | Arquivo |
|---|---|
| Regras de gravação e alertas de burn rate | `gitops/base/observability/prometheusrule-slo.yaml` |
| Testes unitários das regras | `tests/slo/rules_test.yaml`, executados no pipeline `gitops CI` |
| Painel de SLOs e error budget | `gitops/base/observability/dashboard-sre.yaml` |
| Roteamento e inibição dos alertas | `gitops/apps/kube-prometheus-stack.yaml` |
| Resposta ao alerta | `runbooks/error-budget.md` |
