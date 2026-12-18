# Roteiro do dia de cluster

Sequência para subir o ambiente, validar e encerrar no mesmo dia. As stacks `bootstrap` e `persistent` ficam sempre de pé; só a `main` sobe e desce.

## 0. Uma única vez: segredos locais

```bash
cp scripts/secrets.env.example ~/.solidarytech-secrets.env
```

Preencha todos os campos: as credenciais do New Relic, a senha do Grafana, a chave do PagerDuty e os dois webhooks do Discord. O arquivo fica fora do repositório.

Crie as condições de anomalia do New Relic, que não dependem do cluster e permanecem ativas entre as sessões:

```bash
bash scripts/aiops.sh init
bash scripts/aiops.sh apply
python scripts/aiops-correlacao.py
```

## 1. Subir a infraestrutura (cerca de 20 minutos)

```bash
terraform -chdir=infra/main init
terraform -chdir=infra/main apply
```

No primeiro `apply` de um cluster novo, os recursos que falam com o Kubernetes podem falhar com `namespaces is forbidden` ou `Kubernetes cluster unreachable`, porque a permissão de acesso ao EKS leva alguns segundos para propagar. Basta rodar o `apply` de novo.

## 2. Bootstrap

```bash
bash scripts/bootstrap-cluster.sh
```

Cria os Secrets dos bancos a partir do Secrets Manager, os Secrets do New Relic e do Grafana, e entrega as Applications ao ArgoCD. Os Jobs de schema rodam sozinhos antes do primeiro sync.

## 3. Validar

```bash
kubectl get applications -n argocd
kubectl get pods -n solidarytech
ALB=$(kubectl get ingress solidarytech -n solidarytech -o jsonpath='{.status.loadBalancer.ingress[0].hostname}')
curl -s "http://$ALB/ngos"
curl -s -X POST "http://$ALB/donations" -H 'Content-Type: application/json' -d '{"ngo_id":1,"amount":25,"donor_name":"Teste"}'
curl -s -X POST "http://$ALB/volunteers" -H 'Content-Type: application/json' -d '{"name":"Teste","email":"teste@exemplo.org","ngo_id":1}'
python scripts/auditar-tags.py
```

O ALB leva de dois a três minutos para responder depois de criado. A auditoria deve terminar com cobertura de tags de 100%.

### Observabilidade

```bash
kubectl get pods -n observability
kubectl port-forward -n observability svc/kube-prometheus-stack-grafana 3000:80
```

No Grafana (`http://localhost:3000`, usuário `admin`), o dashboard **SolidaryTech · Visão Geral** deve mostrar tráfego dos três serviços depois das requisições de teste. No New Relic, os três serviços aparecem em **APM & Services** em poucos minutos.

## 4. Encerrar (obrigatório no mesmo dia)

```bash
bash scripts/encerrar-ambiente.sh
```

O script remove o Ingress, espera o controlador apagar o ALB e só então roda o `terraform destroy`. Destruir direto deixaria o ALB órfão, cobrando por hora e impedindo a remoção da VPC.
