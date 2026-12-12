import argparse
import json
import math
import sys
import urllib.parse
import urllib.request

SERVICOS = ["donation-service", "donation-worker", "ngo-service", "volunteer-service"]
MI = 1024 * 1024


def consultar(prometheus, expr):
    url = f"{prometheus}/api/v1/query?" + urllib.parse.urlencode({"query": expr})
    with urllib.request.urlopen(url, timeout=30) as resposta:
        dados = json.load(resposta)
    return {r["metric"].get("container") or r["metric"].get("deployment"): float(r["value"][1]) for r in dados["data"]["result"]}


def arredondar(valor, passo):
    return int(math.ceil(valor / passo) * passo)


def main():
    parser = argparse.ArgumentParser(description="Compara o consumo real dos serviços com os requests e limits configurados.")
    parser.add_argument("--prometheus", default="http://localhost:9090")
    parser.add_argument("--janela", default="30m", help="intervalo analisado, terminando agora")
    parser.add_argument("--folga", type=float, default=1.2, help="margem sobre o consumo observado")
    args = parser.parse_args()
    sys.stdout.reconfigure(encoding="utf-8")

    filtro = 'namespace="solidarytech",container=~"' + "|".join(SERVICOS) + '"'
    w = args.janela
    cpu_p95 = consultar(args.prometheus, f"max by (container) (quantile_over_time(0.95, rate(container_cpu_usage_seconds_total{{{filtro}}}[1m])[{w}:30s]))")
    cpu_max = consultar(args.prometheus, f"max by (container) (max_over_time(rate(container_cpu_usage_seconds_total{{{filtro}}}[1m])[{w}:30s]))")
    mem_max = consultar(args.prometheus, f"max by (container) (max_over_time(container_memory_working_set_bytes{{{filtro}}}[{w}]))")
    cpu_req = consultar(args.prometheus, f'max by (container) (kube_pod_container_resource_requests{{{filtro},resource="cpu"}})')
    mem_req = consultar(args.prometheus, f'max by (container) (kube_pod_container_resource_requests{{{filtro},resource="memory"}})')
    mem_lim = consultar(args.prometheus, f'max by (container) (kube_pod_container_resource_limits{{{filtro},resource="memory"}})')
    replicas = consultar(args.prometheus, f'max by (deployment) (max_over_time(kube_deployment_status_replicas{{namespace="solidarytech"}}[{w}]))')

    print(f"Janela analisada: últimos {w}; margem de {args.folga - 1:.0%} sobre o observado\n")
    print("| Serviço | Réplicas (máx.) | CPU p95 | CPU pico | CPU request atual | CPU request sugerido | Memória pico | Memória request atual | Memória request sugerido | Memória limit atual | Memória limit sugerido |")
    print("|---|---|---|---|---|---|---|---|---|---|---|")
    for s in SERVICOS:
        if s not in cpu_p95:
            print(f"| {s} | sem dados |  |  |  |  |  |  |  |  |  |")
            continue
        cpu_sug = max(10, arredondar(cpu_p95[s] * 1000 * args.folga, 5))
        mem_sug = max(16, arredondar(mem_max[s] / MI * args.folga, 8))
        lim_sug = max(arredondar(mem_max[s] / MI * 2, 16), mem_sug + 16)
        print(
            f"| {s} | {replicas.get(s, 0):.0f} | {cpu_p95[s]*1000:.0f}m | {cpu_max[s]*1000:.0f}m | "
            f"{cpu_req.get(s, 0)*1000:.0f}m | {cpu_sug}m | {mem_max[s]/MI:.0f}Mi | {mem_req.get(s, 0)/MI:.0f}Mi | "
            f"{mem_sug}Mi | {mem_lim.get(s, 0)/MI:.0f}Mi | {lim_sug}Mi |"
        )


if __name__ == "__main__":
    main()
