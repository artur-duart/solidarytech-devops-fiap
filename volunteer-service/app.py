import base64
import binascii
import json
import os
import sys
import uuid
import time
import logging
import boto3
from boto3.dynamodb.conditions import Key
from flask import Flask, request, jsonify
from dotenv import load_dotenv

logging.basicConfig(level=logging.INFO, format='%(asctime)s - %(levelname)s - %(message)s')
log = logging.getLogger(__name__)

load_dotenv()

app = Flask(__name__)

AWS_REGION = os.getenv("AWS_REGION", "us-east-1")
DYNAMODB_TABLE = os.getenv("AWS_DYNAMODB_TABLE")
NGO_INDEX = os.getenv("AWS_DYNAMODB_NGO_INDEX", "ngo_id-index")

if not DYNAMODB_TABLE:
    log.critical("Erro: AWS_DYNAMODB_TABLE não definida.")
    sys.exit(1)

try:
    dynamodb = boto3.resource("dynamodb", region_name=AWS_REGION)
    table = dynamodb.Table(DYNAMODB_TABLE)
    log.info(f"Conectado à tabela DynamoDB: {DYNAMODB_TABLE}")
except Exception as e:
    log.critical(f"Falha ao conectar no DynamoDB: {e}")
    sys.exit(1)

@app.route('/health')
def health():
    return jsonify({"status": "ok", "service": "volunteer-service"})

@app.route('/volunteers', methods=['POST'])
def register_volunteer():
    data = request.get_json()
    if not data or not all(k in data for k in ('name', 'email', 'ngo_id')):
        return jsonify({"error": "Campos obrigatórios ausentes"}), 400
    
    volunteer_id = str(uuid.uuid4())
    item = {
        'volunteer_id': volunteer_id,
        'name': data['name'],
        'email': data['email'],
        'ngo_id': int(data['ngo_id']),
        'registered_at': str(int(time.time()))
    }
    
    try:
        table.put_item(Item=item)
        return jsonify(item), 201
    except Exception as e:
        log.error(f"Erro ao salvar voluntário no DynamoDB: {e}")
        return jsonify({"error": "Erro interno ao processar dados"}), 500

TAMANHO_PADRAO_PAGINA = 50
TAMANHO_MAXIMO_PAGINA = 200


def codificar_cursor(chave):
    dados = {'volunteer_id': chave['volunteer_id'], 'ngo_id': int(chave['ngo_id'])}
    return base64.urlsafe_b64encode(json.dumps(dados).encode()).decode()


def decodificar_cursor(cursor, ngo_id):
    try:
        dados = json.loads(base64.urlsafe_b64decode(cursor.encode()))
    except (binascii.Error, ValueError, UnicodeDecodeError):
        return None
    if not isinstance(dados, dict) or set(dados) != {'volunteer_id', 'ngo_id'} or dados['ngo_id'] != ngo_id:
        return None
    return dados


@app.route('/volunteers/<int:ngo_id>', methods=['GET'])
def get_volunteers_by_ngo(ngo_id):
    bruto = request.args.get('limit', str(TAMANHO_PADRAO_PAGINA))
    limite = int(bruto) if bruto.isdigit() else 0
    if not 1 <= limite <= TAMANHO_MAXIMO_PAGINA:
        return jsonify({"error": f"limit deve estar entre 1 e {TAMANHO_MAXIMO_PAGINA}"}), 400

    consulta = {'IndexName': NGO_INDEX, 'KeyConditionExpression': Key('ngo_id').eq(ngo_id), 'Limit': limite}
    cursor = request.args.get('cursor')
    if cursor:
        inicio = decodificar_cursor(cursor, ngo_id)
        if inicio is None:
            return jsonify({"error": "cursor inválido"}), 400
        consulta['ExclusiveStartKey'] = inicio

    try:
        response = table.query(**consulta)
    except Exception as e:
        log.error(f"Erro ao buscar dados no DynamoDB: {e}")
        return jsonify({"error": "Erro interno"}), 500

    voluntarios = response.get('Items', [])
    for voluntario in voluntarios:
        voluntario['ngo_id'] = int(voluntario['ngo_id'])
    resposta = jsonify(voluntarios)
    if 'LastEvaluatedKey' in response:
        resposta.headers['X-Next-Cursor'] = codificar_cursor(response['LastEvaluatedKey'])
    return resposta, 200


if __name__ == '__main__':
    port = int(os.getenv("PORT", 8083))
    app.run(host='0.0.0.0', port=port)