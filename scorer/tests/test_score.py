import logging

import psycopg
import pytest
from fastapi.testclient import TestClient

from scorer.app import app, get_loader

D = 86400
BODY = {"operator_code": "P1", "player_id": "S01"}
EVENTS = [
    {"event_order": 1, "event_type": "DEPOSIT", "seconds_from_first_event": 8 * D, "payment_amount_eur": 1500},
    {"event_order": 2, "event_type": "DEPOSIT", "seconds_from_first_event": 9 * D, "payment_amount_eur": 1000},
]


@pytest.fixture
def client():
    yield TestClient(app)
    app.dependency_overrides.clear()


def use_loader(fn):
    app.dependency_overrides[get_loader] = lambda: fn


def test_score_returns_baseline(client):
    use_loader(lambda op, pid: EVENTS)
    r = client.post("/score", json=BODY)
    assert r.status_code == 200
    body = r.json()
    assert body["model_version"] == "baseline-rule-v0"
    assert body["score"] == round(2500 / 4500, 4)
    assert body["last_event_order"] == 2
    assert [x["code"] for x in body["reasons"]][0] == "deposits_30d"


def test_score_404_without_events(client):
    use_loader(lambda op, pid: [])
    r = client.post("/score", json=BODY)
    assert r.status_code == 404
    assert r.json() == {"detail": "no events"}


def test_score_503_when_read_fails(client, caplog):
    def boom(op, pid):
        raise psycopg.OperationalError("password for user x")

    use_loader(boom)
    with caplog.at_level(logging.WARNING, logger="scorer"):
        r = client.post("/score", json=BODY)
    assert r.status_code == 503
    assert r.json() == {"detail": "database unavailable"}
    assert "OperationalError" in caplog.text
    assert "password for user x" not in caplog.text
    assert "S01" not in caplog.text


def test_score_422_on_bad_body(client):
    use_loader(lambda op, pid: EVENTS)
    assert client.post("/score", json={"operator_code": "P1"}).status_code == 422


def test_loader_receives_operator_and_player(client):
    seen = []

    def rec(op, pid):
        seen.append((op, pid))
        return EVENTS

    use_loader(rec)
    client.post("/score", json=BODY)
    assert seen == [("P1", "S01")]
