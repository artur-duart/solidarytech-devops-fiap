# Rightsizing (FinOps · Fase Otimizar)

No Kubernetes, cada serviço reserva uma quantidade de CPU e memória (`requests`), e essa reserva ocupa espaço nos nós mesmo quando não é usada. Reservar demais faz a ONG pagar por máquinas ociosas. Reservar de menos deixa o serviço lento quando o cluster enche. Este documento registra como os valores foram medidos, o que mudou e quanto se espera economizar.

## Como foi medido

O teste [`tests/carga/rightsizing.yaml`](../../tests/carga/rightsizing.yaml) simula um dia de campanha: 23 minutos de tráfego misto, com pico de 60 requisições por segundo. Enquanto isso, o Prometheus registra o consumo de cada contêiner, e o script [`scripts/rightsizing.py`](../../scripts/rightsizing.py) compara o consumo com a reserva e sugere valores com 20% de folga.

A primeira medição apontou um problema no código, e não nas reservas: as listagens devolviam tabelas inteiras. Dimensionar por ela significaria comprar CPU para compensar uma consulta mal feita. As listagens foram paginadas, e os valores abaixo usam a terceira rodada, com zero falhas e p95 de 13,9 ms.

## O que mudou nos serviços

| Serviço | CPU medida (p95) | CPU reservada | Memória no pico | Memória reservada | Limite de memória |
|---|---|---|---|---|---|
| donation-service | 29m | 100m → **50m** | 14Mi | 64Mi → **32Mi** | 128Mi → **64Mi** |
| donation-worker | 34m | 25m → **50m** | 10Mi | 32Mi → **24Mi** | 64Mi |
| ngo-service | 91m | 50m → **110m** | 119Mi | 128Mi → **144Mi** | 256Mi |
| volunteer-service | 94m | 150m → **130m** | 173Mi | 192Mi → **208Mi** | 384Mi |

Os valores são por pod. Com o número mínimo de réplicas, a reserva total passa de 575m para 520m de CPU e de 672Mi para 648Mi de memória.

A redução total é pequena porque o ajuste ocorreu nos dois sentidos. O `donation-service` reservava mais que o triplo do necessário, enquanto o `ngo-service` e o `donation-worker` consumiam mais do que reservavam e poderiam ficar sem CPU em um nó cheio.

**Relação com o autoscaling.** O HPA cria réplicas quando o uso passa de 70% da CPU reservada, portanto reduzir a reserva também antecipa o escalonamento. Os 50m do `donation-service` e os 130m do `volunteer-service` foram escolhidos para que o pico medido caiba nas duas réplicas mínimas, e só um tráfego maior acione novas.

## Onde está a economia: os nós

A AWS cobra pelos nós, e não pelos pods. Na carga mais pesada, o cluster inteiro usou 1,42 vCPU e 2,69 GiB, em duas máquinas que somam 4 vCPUs e 16 GiB.

| Opção | Preço por hora | Custo em 730 h | Se um nó cair |
|---|---|---|---|
| 2 × t3.large (antes) | US$ 0,1664 | US$ 121,47 | resta 1 nó, com 8 GiB |
| 2 × t3.medium | US$ 0,0832 | US$ 60,74 | resta 1 nó, com 4 GiB: não comporta a plataforma |
| **3 × t3.medium (escolhida)** | **US$ 0,1248** | **US$ 91,10** | restam 2 nós, com 8 GiB |

Preços sob demanda em us-east-1, consultados na API de preços da AWS em 17/12/2026. A escolha reduz em 25% o custo de computação, ou US$ 30,37 por mês com o ambiente ligado o tempo todo. O terceiro disco de 20 GiB custa cerca de US$ 1,60 e deixa a economia líquida próxima de US$ 28,80.

A opção mais barata foi descartada porque a queda de um nó derrubaria a plataforma. Três nós menores mantêm a mesma CPU de base garantida pela família T3 (1,2 vCPU) e perdem um terço da capacidade em uma falha, em vez da metade.

Nós menores aceitam menos pods: 17 por t3.medium no modo padrão de rede. A plataforma tem cerca de 42 pods com três nós, o que caberia nos 51 disponíveis, mas não nos 34 que restariam após uma falha. Por isso a opção `ENABLE_PREFIX_DELEGATION` foi ativada no plugin de rede do EKS, que passa a entregar blocos de endereços e elimina essa restrição.

## Validação após a mudança

A mesma carga de campanha foi repetida em 18/12/2026, já com os novos valores e os três nós `t3.medium`.

| Critério | Resultado | Situação |
|---|---|---|
| Zero falhas e p99 do registro de doação abaixo de 250 ms | 0 falhas em 42.629 requisições; p99 de 24,7 ms | atendido |
| Nenhum pod reiniciado ou pendente | 0 reinícios e 0 pods pendentes; HPA nas 2 réplicas mínimas | atendido |
| Consumo do cluster dentro da capacidade de dois nós | pico de 1,03 vCPU e 3,0 GiB, para 3,9 vCPU e 6,4 GiB alocáveis em dois nós | atendido |

| Rodada | Nós | Falhas | p95 geral | CPU das aplicações no pico |
|---|---|---|---|---|
| Código original | 2 × t3.large | 0% | 147,7 ms | 1,13 vCPU |
| Depois das correções de código | 2 × t3.large | 0% | 13,9 ms | 0,27 vCPU |
| Depois do rightsizing | 3 × t3.medium | 0% | 11,4 ms | 0,29 vCPU |

A mudança foi mantida. O cluster subiu com 42 pods, o número usado na estimativa, e cada nó passou a aceitar até 110 pods com o *prefix delegation*.

Nesta rodada, o `volunteer-service` usou 36m de CPU, contra 94m na anterior. A diferença vem do tamanho da tabela de voluntários, que é recriada a cada ambiente. A reserva de 130m foi mantida, porque reduzir a reserva com base em uma única medição com a tabela vazia deixaria o serviço sem folga quando a tabela crescer.

Evidências: [`docs/evidencias/semana6`](../evidencias/semana6).
