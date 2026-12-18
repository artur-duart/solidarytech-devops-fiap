import json
import os
import sys
import urllib.request
from pathlib import Path

NOME = "SolidaryTech: mesma jornada de doacao"
POLITICA = "SolidaryTech AIOps"
JANELA_MS = 20 * 60 * 1000


def carregar_segredos():
    arquivo = Path(os.environ.get("SOLIDARYTECH_SECRETS", Path.home() / ".solidarytech-secrets.env"))
    valores = {}
    for linha in arquivo.read_text(encoding="utf-8").splitlines():
        if "=" in linha and not linha.lstrip().startswith("#"):
            chave, valor = linha.split("=", 1)
            valores[chave.strip()] = valor.strip().strip("'\"")
    for chave in ("NEW_RELIC_API_KEY", "NEW_RELIC_ACCOUNT_ID"):
        if not valores.get(chave):
            sys.exit(f"{chave} está vazio em {arquivo}")
    return valores["NEW_RELIC_API_KEY"], int(valores["NEW_RELIC_ACCOUNT_ID"])


def nerdgraph(chave, consulta, variaveis):
    corpo = json.dumps({"query": consulta, "variables": variaveis}).encode()
    pedido = urllib.request.Request(
        "https://api.newrelic.com/graphql",
        data=corpo,
        headers={"API-Key": chave, "Content-Type": "application/json"},
    )
    resposta = json.load(urllib.request.urlopen(pedido, timeout=60))
    if resposta.get("errors"):
        sys.exit(json.dumps(resposta["errors"], ensure_ascii=False, indent=1))
    return resposta["data"]


def main():
    sys.stdout.reconfigure(encoding="utf-8")
    chave, conta = carregar_segredos()

    dados = nerdgraph(chave, """
        query($conta: Int!, $politica: String!) { actor { account(id: $conta) {
          alerts { policiesSearch(searchCriteria: {name: $politica}) { policies { id name } } }
          aiDecisions { decisions { decisions { id name } } } } } }""", {"conta": conta, "politica": POLITICA})
    conta_dados = dados["actor"]["account"]
    politicas = [p for p in conta_dados["alerts"]["policiesSearch"]["policies"] if p["name"] == POLITICA]
    if not politicas:
        sys.exit(f"política {POLITICA} não encontrada. Rode antes: bash scripts/aiops.sh apply")
    politica_id = politicas[0]["id"]

    existentes = [d for d in conta_dados["aiDecisions"]["decisions"]["decisions"] if d["name"] == NOME]
    if existentes:
        print(f"regra já existe (id {existentes[0]['id']}), nada a fazer")
        return

    regra = {
        "name": NOME,
        "description": "Agrupa em um único issue os incidentes da política de AIOps abertos em até 20 minutos um do outro.",
        "ruleType": "EXPLICIT",
        "source": "USER",
        "correlationWindowLength": JANELA_MS,
        "minCorrelationThreshold": 1,
        "ruleExpression": {
            "and": {
                "left": {"fixedContains": {"container": {"attribute": "labels.policyIds", "select": "FIRST_INCIDENT"}, "value": politica_id}},
                "right": {"fixedContains": {"container": {"attribute": "labels.policyIds", "select": "SECOND_INCIDENT"}, "value": politica_id}},
            }
        },
    }
    criada = nerdgraph(chave, """
        mutation($conta: Int!, $regra: AiDecisionsRuleBlueprint!) {
          aiDecisionsCreateRule(accountId: $conta, rule: $regra) { id name state } }""", {"conta": conta, "regra": regra})
    print(f"regra criada: {criada['aiDecisionsCreateRule']}")


if __name__ == "__main__":
    main()
