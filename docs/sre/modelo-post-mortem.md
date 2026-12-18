# Modelo de post-mortem

Copie este modelo para `docs/sre/post-mortems/AAAA-MM-DD-titulo-curto.md` em até 2 dias úteis após o encerramento de qualquer SEV1 ou SEV2. Para SEV3, o post-mortem é opcional, mas recomendado quando a causa for nova.

O post-mortem é **sem culpados**: ele descreve o que o sistema permitiu que acontecesse, e não quem errou. Escreva "o deploy foi feito sem o teste de carga", e não "fulano esqueceu o teste de carga". Se uma pessoa conseguiu cometer um erro, o processo permitiu esse erro, e é o processo que deve mudar.

---

# Post-mortem: TÍTULO

| Campo | Valor |
|---|---|
| Data | AAAA-MM-DD |
| Severidade | SEV1, SEV2 ou SEV3 |
| Duração do impacto | HH:MM a HH:MM (X minutos) |
| Serviços afetados | |
| Incident Commander | |
| Responsável pelo post-mortem | |
| Situação | rascunho, em revisão ou publicado |

## Resumo

Dois ou três parágrafos que qualquer pessoa da ONG entenda: o que o doador percebeu, por quanto tempo e como foi resolvido.

## Impacto

| Indicador | Valor |
|---|---|
| Doações recusadas | |
| Doações aceitas com atraso acima do SLO | |
| Recibos atrasados | |
| Error budget consumido | X% do orçamento mensal |
| ONGs afetadas | |

## Linha do tempo

Horários em UTC, do primeiro sinal ao encerramento.

| Horário | Evento |
|---|---|
| HH:MM | início do impacto, visto no SLI |
| HH:MM | primeiro alerta |
| HH:MM | alerta reconhecido |
| HH:MM | mitigação aplicada |
| HH:MM | SLI de volta ao objetivo |

## Métricas de resposta

| Métrica | Valor | Meta |
|---|---|---|
| MTTD | | abaixo de 5 minutos |
| MTTA | | abaixo de 5 minutos no SEV1 |
| MTTR | | abaixo de 30 minutos no SEV1 |

## Causa

Descreva a cadeia de causas, e não uma causa única. A técnica dos cinco porquês ajuda: pergunte por que o problema aconteceu e, a cada resposta, pergunte de novo, até chegar a uma condição do sistema ou do processo.

## O que funcionou

Detecção, ferramentas, runbooks e decisões que ajudaram. É o que deve ser preservado.

## O que não funcionou

Lacunas de monitoramento, runbooks desatualizados, passos lentos ou confusos.

## Onde tivemos sorte

Situações que poderiam ter piorado o incidente e não pioraram por acaso. Geralmente são os próximos incidentes.

## Ações corretivas

| Ação | Tipo | Responsável | Prazo | Situação |
|---|---|---|---|---|
| | prevenir, detectar ou mitigar | | | aberta |

Toda ação precisa de responsável e prazo. Uma ação sem dono não será feita.

## Lições aprendidas

O que este incidente ensina para outros serviços ou outros times.
