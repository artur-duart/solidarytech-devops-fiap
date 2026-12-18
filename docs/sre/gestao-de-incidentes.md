# Gestão de incidentes

Este documento define o que a SolidaryTech faz quando algo dá errado em produção: como o problema é percebido, quem coordena a resposta, como as ONGs parceiras são informadas e como o aprendizado vira melhoria. O processo segue o ciclo de resposta do Google SRE e do NIST SP 800-61 (detecção, mitigação, resolução e aprendizado), adaptado a um time pequeno.

## 1. Ciclo de vida

| Etapa | O que acontece | Ferramenta | Meta |
|---|---|---|---|
| 1. Detecção | Um alerta de SLO ou uma anomalia indica que algo mudou | Prometheus e Alertmanager; New Relic | MTTD abaixo de 5 minutos |
| 2. Triagem | Quem está de plantão reconhece o alerta, confere o impacto e define a severidade | PagerDuty; Discord | MTTA abaixo de 5 minutos no SEV1 |
| 3. Mobilização | Os papéis são assumidos e um canal do incidente é aberto | Discord | Imediato no SEV1 |
| 4. Mitigação | O impacto no doador é reduzido antes de se conhecer a causa | Runbooks; Argo CD; HPA | Doações voltam a ser aceitas |
| 5. Resolução | A causa é corrigida e o SLI volta ao objetivo | Git e Argo CD | MTTR abaixo de 30 minutos no SEV1 |
| 6. Comunicação | As ONGs recebem o aviso de início, a atualização e o encerramento | Status e e-mail | Primeiro aviso em até 30 minutos (SLA) |
| 7. Aprendizado | O post-mortem sem culpados registra as causas e as ações corretivas | [Modelo de post-mortem](modelo-post-mortem.md) | Publicado em até 5 dias úteis |

A mitigação vem antes da resolução. Se uma versão nova causou o problema, ela é revertida primeiro e investigada depois. Um doador não pode esperar a análise da causa.

## 2. Detecção: de onde vêm os sinais

A plataforma tem duas camadas de detecção, com papéis diferentes.

| Camada | Exemplo | Severidade inicial | Destino |
|---|---|---|---|
| Alerta de SLO por burn rate | `SLODisponibilidadeQueimaRapida` | definida pelo nível do alerta (N1 a N3) | PagerDuty e Discord |
| Anomalia (AIOps) | latência das doações fora do padrão aprendido | SEV3 até a triagem confirmar impacto | Discord |
| Autocura do Kubernetes | pod reiniciado pela liveness, réplica criada pelo HPA | não abre incidente | eventos do cluster |

O New Relic agrupa em um único issue os alertas que surgem juntos (regra de correlação `SolidaryTech: mesma jornada de doacao`, criada por [`scripts/aiops-correlacao.py`](../../scripts/aiops-correlacao.py)). Assim, um mesmo problema não gera várias notificações separadas. A correlação depende de uma opção da política que só pode ser ligada pelo painel, conforme [`docs/aiops/deteccao-de-anomalias.md`](../aiops/deteccao-de-anomalias.md).

O primeiro exercício deste processo está registrado em [`post-mortems/2026-12-18-bloqueio-tabela-doacoes.md`](post-mortems/2026-12-18-bloqueio-tabela-doacoes.md).

## 3. Triagem e severidade

A severidade é decidida pelo impacto na jornada de doação, e não pela causa técnica.

| Severidade | Critério | Exemplos | Resposta |
|---|---|---|---|
| **SEV1** | Doações recusadas ou perdidas, ou dados pessoais expostos | `POST /donations` com erros 5xx; vazamento de dados de doadores | Plantão acionado pelo PagerDuty a qualquer hora; todos os papéis assumidos; aviso às ONGs |
| **SEV2** | Doações aceitas, mas com experiência degradada ou recibos atrasados | latência acima do SLO; fila de recibos crescendo | No horário comercial, em até 1 hora; aviso às ONGs se passar de 1 hora |
| **SEV3** | Sem impacto visível para o doador | anomalia sem violação de SLO; falha em serviço de apoio com fila de retentativas | No mesmo dia útil; sem aviso externo |

Na dúvida, escolha a severidade mais alta. Rebaixar um incidente custa pouco. Subestimar um incidente custa doações.

Os níveis de alerta da Fase 4 correspondem às severidades: N1 abre SEV1, N2 abre SEV2 e N3 abre SEV3.

## 4. Papéis

Em um time pequeno, a mesma pessoa pode acumular papéis, mas cada papel precisa de um responsável declarado no canal do incidente.

| Papel | Responsabilidade | Não faz |
|---|---|---|
| **Incident Commander (IC)** | Coordena a resposta, define prioridades, decide quando mitigar e quando encerrar | Não digita comandos: delega e acompanha |
| **Operações** | Executa os runbooks, aplica a mitigação e informa o resultado ao IC | Não muda o plano sem avisar o IC |
| **Comunicação** | Mantém as ONGs e a diretoria informadas, nos prazos do SLA | Não promete prazos que o IC não confirmou |
| **Responsável pelo post-mortem** | Reúne a linha do tempo e conduz a revisão sem culpados | Não aponta culpados |

Quem reconhece o alerta é o IC até passar o papel formalmente, com a frase "passo o comando para fulano" no canal.

## 5. Mitigação

Toda mudança em produção passa pelo Git, inclusive durante um incidente. O Argo CD desfaz alterações feitas direto no cluster, então uma correção manual some na sincronização seguinte.

| Situação | Mitigação | Tempo típico |
|---|---|---|
| Problema após um deploy | `git revert` do commit da imagem; o Argo CD aplica a versão anterior | 3 a 5 minutos |
| Tráfego acima da capacidade | aumentar `maxReplicas` do HPA pelo Git | 2 a 3 minutos |
| Pod travado | `kubectl rollout restart` (não altera o estado declarado) | 1 minuto |
| Bloqueio no banco | encerrar a sessão que bloqueia, conforme o [runbook de anomalias](../../runbooks/anomalias-aiops.md) | 1 minuto |

O que a plataforma já resolve sozinha: a liveness probe reinicia processos travados, o HPA cria réplicas no pico, o PDB impede que uma manutenção derrube todas as réplicas, a fila SQS guarda as doações quando o worker para, e a DLQ separa eventos ilegíveis após 5 tentativas.

## 6. Comunicação com as ONGs

| Momento | Prazo | Conteúdo |
|---|---|---|
| Início | até 30 minutos do início do impacto (SLA) | o que está afetado, se doações estão sendo perdidas, próxima atualização |
| Atualização | a cada 1 hora no SEV1 e a cada 4 horas no SEV2 | o que já foi feito, situação atual |
| Encerramento | ao resolver | duração, impacto, se alguma doação precisa ser refeita |
| Relatório | até 5 dias úteis | post-mortem resumido, sem detalhes internos sensíveis |

Modelo da primeira mensagem:

> **[SolidaryTech] Instabilidade no registro de doações**
> Desde as HH:MM, parte das doações está demorando mais para ser confirmada. Nenhuma doação confirmada foi perdida. O time já está atuando, e a próxima atualização será às HH:MM.

## 7. Métricas de incidente

| Métrica | Como medir | Meta |
|---|---|---|
| MTTD | início do impacto no SLI até o primeiro alerta | abaixo de 5 minutos |
| MTTA | alerta até o reconhecimento no PagerDuty | abaixo de 5 minutos no SEV1 |
| MTTR | alerta até o SLI voltar ao objetivo | abaixo de 30 minutos no SEV1 |
| Incidentes repetidos | incidentes com a mesma causa de um post-mortem anterior | zero |

O incidente repetido é o indicador de maturidade mais importante: um incidente que se repete mostra que o post-mortem não gerou mudança real.

## 8. Do incidente à automação

Cada post-mortem precisa responder se a mitigação aplicada pode ser automatizada. A sequência esperada é: o problema aparece, recebe um runbook, o runbook é executado algumas vezes e, se for sempre igual, vira automação, como já aconteceu com a liveness probe, o HPA e a DLQ.
