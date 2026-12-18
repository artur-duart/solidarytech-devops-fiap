# Detecção de anomalias (AIOps)

Um alerta de limite fixo avisa quando um número combinado é ultrapassado. No caso das doações, esse número é 250 ms. Como o registro normalmente leva poucos milissegundos, ele pode ficar dez vezes mais lento sem que ninguém seja avisado. A detecção de anomalias cobre esse intervalo: o New Relic aprende o comportamento habitual de cada métrica e avisa quando ela se afasta dele.

A configuração está em [`infra/newrelic`](../../infra/newrelic), como código, e usa a telemetria OpenTelemetry que os serviços já enviam.

## O que é vigiado

| Anomalia | Métrica | Quando avisa |
|---|---|---|
| Latência das doações | p95 do `POST /donations` | 3 desvios acima do previsto por 3 minutos |
| Erros nas doações | proporção de respostas 5xx | 3 desvios acima do previsto por 3 minutos |
| Queda no volume de doações | doações recebidas por minuto | 4 desvios abaixo do previsto por 5 minutos |
| Atraso dos recibos | p95 entre a doação e o recibo | 3 desvios acima do previsto por 3 minutos |
| Latência dos serviços de apoio | p95 do `ngo-service` e do `volunteer-service` | 3 desvios acima do previsto por 5 minutos |

A queda de volume é a que um limite fixo dificilmente cobre. Se o site de uma ONG parceira parar de enviar doações, nenhum erro será registrado na plataforma, e o único sinal será o silêncio.

Uma sexta condição, de limite fixo em 250 ms, serve apenas de referência para comparar os tempos de detecção.

## Papel de cada ferramenta

| Camada | Pergunta que responde | Destino |
|---|---|---|
| Alertas de SLO (Prometheus) | O doador está sendo prejudicado a ponto de consumir o error budget? | PagerDuty e Discord |
| Anomalias (New Relic) | Algo mudou em relação ao normal, mesmo sem prejuízo ao doador? | Discord |

Anomalias não acionam o plantão. Um desvio estatístico é motivo para investigar, e não para acordar alguém, o que evita a fadiga de alertas.

## Como demonstrar

O teste [`tests/caos/bloqueio-progressivo.yaml`](../../tests/caos/bloqueio-progressivo.yaml) reproduz um problema comum: uma rotina que trava a tabela de doações por períodos cada vez maiores. São três etapas de 7 minutos.

| Etapa | Bloqueio | p95 medido no ensaio local | Expectativa |
|---|---|---|---|
| Normal | nenhum | 3 ms | nenhum aviso |
| 1 | 60 ms | 60 ms | anomalia avisa; limite fixo em silêncio |
| 2 | 150 ms | 140 ms | anomalia ativa; limite fixo em silêncio |
| 3 | 600 ms | 551 ms | limite fixo dispara |

O ensaio local mediu inserções diretas em um PostgreSQL, sem a aplicação.

## Resultado no cluster (18/12/2026)

| Etapa | p95 medido no cluster | O que aconteceu |
|---|---|---|
| Normal | 4,8 ms | nenhum aviso |
| 1 (60 ms), a partir de 02:08:29 | 67 ms | **anomalia abriu às 02:14:14**, 5 min 45 s após o início |
| 2 (150 ms), a partir de 02:15:29 | 225 ms | anomalia ativa; limite fixo em silêncio, ainda dentro do SLO |
| 3 (600 ms), a partir de 02:22:30 | 681 ms | **limite fixo abriu às 02:28:10**, 19 min 41 s após o início |

A anomalia avisou 13 minutos e 56 segundos antes do limite fixo, e 8 minutos antes de a latência ultrapassar o SLO. Nenhuma doação foi recusada. Todos os avisos chegaram ao Discord em até 14 segundos, e os incidentes fecharam sozinhos cerca de 6 minutos após o fim da degradação. A análise completa está no [post-mortem do exercício](../sre/post-mortems/2026-12-18-bloqueio-tabela-doacoes.md).

Na mesma sessão, a anomalia de atraso dos recibos abriu sem nenhuma falha injetada, durante o pico do teste de carga: o tempo entre a doação e o recibo subiu de cerca de 0,25 s para 2 s, porque o `donation-worker` processa a fila com uma única réplica. O SLO de 60 s não foi ameaçado, e o aviso apontou um limite de capacidade para campanhas maiores.

![p95 do registro de doação nos três degraus](../evidencias/semana6/04-newrelic-p95-doacoes-tres-degraus.png)

```bash
kubectl apply -f tests/carga/rightsizing.yaml
kubectl wait --for=condition=complete job/carga-rightsizing -n solidarytech --timeout=40m
kubectl apply -f tests/carga/estavel.yaml
```

Depois de pelo menos 60 minutos de tráfego estável, para o New Relic aprender o padrão:

```bash
kubectl apply -f tests/caos/bloqueio-progressivo.yaml
kubectl logs -n solidarytech job/caos-bloqueio-progressivo -f
```

O log informa o horário de início de cada etapa. Para interromper a degradação a qualquer momento:

```bash
kubectl delete -f tests/caos/bloqueio-progressivo.yaml
```

## Como aplicar

As credenciais ficam em `~/.solidarytech-secrets.env`, fora do repositório: `NEW_RELIC_API_KEY`, do tipo User e iniciada por `NRAK-`, e `NEW_RELIC_ACCOUNT_ID`.

```bash
bash scripts/aiops.sh init
bash scripts/aiops.sh apply
python scripts/aiops-correlacao.py
```

O último comando cria a regra de correlação `SolidaryTech: mesma jornada de doacao`, que agrupa em um único issue os alertas abertos em até 20 minutos um do outro. O provider do Terraform não oferece esse recurso, então ele é criado pela API do New Relic (NerdGraph), e o script não duplica a regra se rodar de novo.

A correlação só vale para políticas ligadas a ela. Essa opção não está disponível nem no Terraform nem na API desta conta, então é o único passo manual: em **Alerts > Alert policies > SolidaryTech AIOps**, marque **Correlate and suppress noise**. No exercício de 18/12, a opção ainda estava desligada, e os três alertas do mesmo problema viraram três issues separados.

Os recursos não dependem do cluster. Quando o ambiente é desligado, as métricas param de chegar e as condições ficam sem avaliação, sem gerar avisos.

## Limitação conhecida

O New Relic prevê melhor quando tem semanas de histórico, pois aprende também a diferença entre dias e horários. Como este ambiente é ligado por algumas horas e desligado para não gerar custo, a previsão se apoia apenas no tráfego recente. Em produção contínua, a sensibilidade de cada condição deve ser revista após o primeiro mês.
