from unittest import mock

VOLUNTARIO = {"name": "Joao", "email": "joao@exemplo.org", "ngo_id": 1}


def test_health(client):
    resposta = client.get("/health")

    assert resposta.status_code == 200
    assert resposta.get_json() == {"status": "ok", "service": "volunteer-service"}


def test_inscreve_voluntario(client, volunteer_app):
    resposta = client.post("/volunteers", json=VOLUNTARIO)

    assert resposta.status_code == 201
    corpo = resposta.get_json()
    salvo = volunteer_app.table.get_item(Key={"volunteer_id": corpo["volunteer_id"]})["Item"]
    assert salvo["email"] == "joao@exemplo.org"


def test_rejeita_voluntario_sem_campos_obrigatorios(client):
    resposta = client.post("/volunteers", json={"name": "Sem ONG"})

    assert resposta.status_code == 400


def test_lista_apenas_voluntarios_da_ong(client):
    client.post("/volunteers", json=VOLUNTARIO)
    client.post("/volunteers", json={"name": "Ana", "email": "ana@exemplo.org", "ngo_id": 2})

    resposta = client.get("/volunteers/1")

    assert resposta.status_code == 200
    voluntarios = resposta.get_json()
    assert [v["email"] for v in voluntarios] == ["joao@exemplo.org"]


def test_ngo_id_mantem_o_mesmo_tipo_na_inscricao_e_na_listagem(client):
    inscrito = client.post("/volunteers", json=VOLUNTARIO).get_json()

    listado = client.get("/volunteers/1").get_json()[0]

    assert inscrito["ngo_id"] == listado["ngo_id"] == 1


def test_falha_no_dynamodb_retorna_500(client, volunteer_app):
    with mock.patch.object(volunteer_app.table, "put_item", side_effect=RuntimeError("throttling")):
        resposta = client.post("/volunteers", json=VOLUNTARIO)

    assert resposta.status_code == 500


def test_listagem_consulta_o_indice_sem_varrer_a_tabela(client, volunteer_app):
    client.post("/volunteers", json=VOLUNTARIO)

    with mock.patch.object(volunteer_app.table, "scan", side_effect=AssertionError("Scan proibido")):
        resposta = client.get("/volunteers/1")

    assert resposta.status_code == 200
    assert len(resposta.get_json()) == 1


def test_listagem_pagina_pelo_cursor(client):
    for i in range(5):
        client.post("/volunteers", json={"name": f"V{i}", "email": f"v{i}@exemplo.org", "ngo_id": 1})

    vistos = []
    cursor = None
    while True:
        url = "/volunteers/1?limit=2" + (f"&cursor={cursor}" if cursor else "")
        resposta = client.get(url)
        assert resposta.status_code == 200
        pagina = resposta.get_json()
        assert len(pagina) <= 2
        vistos += [v["email"] for v in pagina]
        cursor = resposta.headers.get("X-Next-Cursor")
        if not cursor:
            break

    assert sorted(vistos) == sorted(f"v{i}@exemplo.org" for i in range(5))


def test_listagem_rejeita_paginacao_invalida(client):
    for consulta in ["limit=0", "limit=201", "limit=abc", "cursor=lixo", "cursor=eyJ4IjoxfQ=="]:
        assert client.get(f"/volunteers/1?{consulta}").status_code == 400, consulta


def test_cursor_de_outra_ong_e_rejeitado(client, volunteer_app):
    cursor = volunteer_app.codificar_cursor({"volunteer_id": "abc", "ngo_id": 2})

    assert client.get(f"/volunteers/1?cursor={cursor}").status_code == 400
