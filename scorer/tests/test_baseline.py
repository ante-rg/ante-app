import pytest

from scorer.baseline import score

D = 86400


def ev(order, secs, typ="BET_PLACED", **kw):
    return {"event_order": order, "event_type": typ, "seconds_from_first_event": secs, **kw}


def dep(order, secs, amt, **kw):
    return ev(order, secs, "DEPOSIT", payment_amount_eur=amt, **kw)


def pad(order, day):
    return ev(order, day * D + 43200, local_hour=12)


def test_score_formula_and_reasons():
    r = score([dep(1, 8 * D, 1500, local_hour=12), dep(2, 9 * D, 1000, local_hour=12)])
    assert r.score == round(2500 / 4500, 4)
    assert r.reasons == [{"code": "deposits_30d", "weight": 1, "text": "Deposited 2,500 € in the last 30 days."}]
    assert r.last_event_order == 2


def test_null_before_day_seven():
    r = score([dep(1, 0, 5000), pad(2, 6)])
    assert r.score is None and r.reasons == [] and r.last_event_order == 2


def test_window_edges():
    r = score([dep(1, 10 * D, 700), dep(2, 11 * D, 300), pad(3, 40)])
    assert r.reasons[0]["text"] == "Deposited 300 € in the last 30 days."


def test_deposits_book_on_session_start_day():
    out = score([ev(1, 10 * D + 84600, local_hour=23), dep(2, 10 * D + 84600 + 2700, 400), pad(3, 40)])
    assert out.score == 0.0 and out.reasons == []
    inn = score([ev(1, 11 * D + 84600, local_hour=23), dep(2, 11 * D + 84600 + 2700, 400), pad(3, 40)])
    assert inn.reasons[0]["text"] == "Deposited 400 € in the last 30 days."


def test_session_splits_after_sixty_minutes():
    start = 10 * D + 84600
    same = score([ev(1, start), dep(2, start + 3600, 400), pad(3, 40)])
    assert same.reasons == []
    split = score([ev(1, start), dep(2, start + 3601, 400), pad(3, 40)])
    assert split.reasons[0]["text"] == "Deposited 400 € in the last 30 days."


def test_missing_and_null_fields():
    r = score([ev(1, 8 * D), dep(2, 8 * D + 10, None), ev(3, 8 * D + 20, stake_eur=None, returned_eur=None)])
    assert r.score == 0.0 and r.reasons == []


def test_empty_events_raises():
    with pytest.raises(ValueError):
        score([])
