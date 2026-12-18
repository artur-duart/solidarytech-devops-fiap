# Post-mortem: lentidão no registro de doações por bloqueio da tabela

| Campo | Valor |
|---|---|
| Data | 2026-12-18 |
| Tipo | Exercício controlado (*game day*), com falha injetada de propósito |
| Severidade | SEV2: doações aceitas, mas com latência acima do SLO |
| Duração do impacto | 02:08 a 02:29 UTC (21 minutos de degradação, 7 deles acima do SLO) |
| Serviços afetados | `donation-service` (registro de doações) e, por consequência, `donation-worker` (recibos) |
| Incident Commander | Artur Duarte |
| Responsável pelo post-mortem | Artur Duarte |
| Situação | publicado |

## Resumo

Durante 21 minutos, uma rotina travou repetidamente a tabela de doações por períodos cada vez maiores: 60 ms, depois 150 ms e por fim 600 ms. Cada nova doação esperava a trava ser liberada antes de ser gravada. Nenhuma doação foi recusada, mas o tempo de confirmação subiu de 5 ms para até 681 ms.

O objetivo do exercício era medir se a detecção de anomalias do New Relic percebe a degradação antes do alerta de limite fixo. Percebeu: a anomalia avisou com 5 minutos e 45 segundos de degradação, quando a latência ainda estava em 67 ms, e o alerta fixo de 250 ms só disparou 14 minutos depois. Todos os alertas fecharam sozinhos cerca de 6 minutos após o fim da degradação.

## Impacto

| Indicador | Valor |
|---|---|
| Doações registradas durante a degradação | 6.311 |
| Doações recusadas (erro 5xx) | 0 |
| Doações confirmadas em mais de 250 ms | 1.171 (18,6%), sendo 1.105 no último degrau |
| Recibos atrasados acima do SLO de 60 s | 0 |
| Error budget de latência consumido | 1.171 requisições lentas. Em um mês com este tráfego contínuo, seria cerca de 1% do orçamento. O painel mostrou 100% consumido porque o Prometheus deste ambiente só tinha as horas do dia (ver "Onde tivemos sorte") |
| ONGs afetadas | nenhuma (ambiente de teste com carga sintética) |

## Linha do tempo

Horários em UTC.

| Horário | Evento |
|---|---|
| 01:06 | Começa a carga estável de 15 requisições por segundo, para o New Relic aprender o comportamento normal |
| 02:08:29 | **Início da degradação**, degrau 1: bloqueios de 60 ms |
| 02:14:14 | **Anomalia de latência abre no New Relic**, com p95 em 67 ms |
| 02:14:22 | Aviso entregue no Discord |
| 02:15:29 | Degrau 2: bloqueios de 150 ms; p95 em 225 ms, ainda dentro do SLO |
| 02:22:30 | Degrau 3: bloqueios de 600 ms; **início do impacto acima do SLO** |
| 02:25:23 | Alerta `SLOLatenciaQueimaLenta` do Prometheus fica pendente |
| 02:28:10 | **Alerta de limite fixo (p95 acima de 250 ms) abre no New Relic** |
| 02:28:18 | Anomalia de atraso dos recibos abre, como consequência das doações represadas |
| 02:29:30 | Fim da degradação (mitigação) |
| 02:35:17 a 02:36:11 | Os três incidentes fecham sozinhos; avisos de encerramento entregues no Discord |

## Métricas de resposta

| Métrica | Anomalia (AIOps) | Limite fixo | Meta |
|---|---|---|---|
| MTTD a partir do início da degradação | **5 min 45 s** | 19 min 41 s | abaixo de 5 minutos |
| MTTD a partir do início do impacto acima do SLO | avisou 8 min 16 s **antes** | 5 min 40 s depois | abaixo de 5 minutos |
| Do fim da degradação ao fechamento do alerta | 6 min 41 s | 6 min 37 s | sem meta |

A anomalia ficou 45 segundos acima da meta de 5 minutos, porque a condição exige 3 minutos de desvio contínuo, somados à janela de agregação de 1 minuto e ao atraso de 1 minuto para a chegada dos dados. Reduzir esse tempo aumentaria os alarmes falsos. A escolha foi mantida.

## Causa

O exercício reproduziu uma causa comum em produção: uma rotina, como um relatório ou uma migração de banco, que trava a tabela inteira enquanto trabalha.

1. Por que as doações ficaram lentas? Porque cada `INSERT` esperava a liberação de uma trava na tabela `donations`.
2. Por que havia trava? Porque uma rotina pediu `LOCK TABLE ... SHARE ROW EXCLUSIVE`, que bloqueia gravações.
3. Por que a rotina podia segurar a trava por tanto tempo? Porque nenhuma rotina de banco da plataforma define limite de espera (`lock_timeout`) nem tempo máximo de execução.
4. Por que isso não foi barrado antes? Porque não existe regra de que rotinas sobre tabelas da jornada de doação rodem fora do horário de campanha ou passem por revisão.

## O que funcionou

- A anomalia avisou quando o doador ainda não percebia nada: 67 ms é lento para a plataforma, mas é rápido para uma pessoa.
- Nenhuma doação foi perdida. A trava atrasou as gravações, sem recusá-las, e o pool de conexões aguentou a espera.
- A notificação no Discord chegou em até 14 segundos após cada abertura e cada encerramento (eventos `NrAiNotification` com status `SUCCESS`).
- O alerta de queima lenta do Prometheus ficou pendente e não disparou. É o comportamento correto: 21 minutos de lentidão não ameaçam o orçamento mensal.
- O runbook de anomalias já trazia a consulta que identifica a sessão que bloqueia, pelo nome da aplicação (`caos-bloqueio-progressivo`).

## O que não funcionou

- **Os três alertas viraram três issues separados.** A regra de correlação foi criada, mas a política não estava ligada à correlação ("Correlate and suppress noise"). A API do New Relic recusa essa opção, e o provider do Terraform não a oferece. Sem correlação, o plantão receberia três avisos para um único problema.
- O painel de SRE mostrou o orçamento de latência esgotado, o que não corresponde a um mês real (ver abaixo).

## Onde tivemos sorte

- **O histórico de SLO não sobrevive ao ambiente.** O Prometheus é recriado a cada subida do cluster, então a janela de 30 dias só contém as horas daquele dia. Um evento pequeno parece consumir o mês inteiro. Em produção contínua isso não aconteceria, mas a medição de SLO não deveria depender de o ambiente ficar ligado.
- A trava escolhida bloqueava só gravações. Uma trava exclusiva (`ACCESS EXCLUSIVE`) teria bloqueado também as leituras e derrubado a listagem de doações.

## Ações corretivas

| Ação | Tipo | Responsável | Prazo | Situação |
|---|---|---|---|---|
| Ligar a correlação na política `SolidaryTech AIOps` pelo painel do New Relic e repetir o exercício para confirmar que os alertas viram um único issue | detectar | Artur Duarte | 22/12/2026 | aberta |
| Registrar os SLOs também como *service levels* do New Relic, que guardam o histórico entre as subidas do cluster | detectar | Artur Duarte | game day de janeiro | aberta |
| Exigir `SET lock_timeout = '2s'` em toda rotina ou migração sobre as tabelas da jornada de doação | prevenir | Artur Duarte | 22/12/2026 | aberta |
| Escalar o `donation-worker` pela profundidade da fila SQS (KEDA), e não por CPU, porque o atraso dos recibos cresce com o volume | mitigar | Artur Duarte | janeiro de 2027 | aberta |

## Lições aprendidas

Alertas de limite fixo e anomalias respondem a perguntas diferentes. O limite fixo diz quando o doador já está sendo prejudicado. A anomalia diz que algo mudou e dá ao time tempo para agir antes disso. Neste exercício, esse tempo foi de 8 minutos.

Medir confiabilidade em um ambiente que liga e desliga exige guardar o histórico fora dele. Caso contrário, o próprio indicador fica errado.
