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
    assert [x["code"] for x in r.reasons] == ["deposits_30d", "night_sessions_7d", "chase_sessions_30d"]
    assert [x["weight"] for x in r.reasons] == [1, 0, 0]
    assert r.reasons[0]["text"] == "Deposited 2,500 € in the last 30 days."
    assert r.last_event_order == 2


def test_null_before_day_seven():
    r = score([dep(1, 0, 5000), pad(2, 6)])
    assert r.score is None and r.reasons == [] and r.last_event_order == 2


def test_window_edges():
    r = score([dep(1, 10 * D, 700), dep(2, 11 * D, 300), pad(3, 40)])
    assert r.reasons[0]["text"] == "Deposited 300 € in the last 30 days."


def test_deposits_book_on_session_start_day():
    out = score([ev(1, 10 * D + 84600, local_hour=23), dep(2, 10 * D + 84600 + 2700, 400), pad(3, 40)])
    assert out.reasons[0]["text"] == "Deposited 0 € in the last 30 days."
    inn = score([ev(1, 11 * D + 84600, local_hour=23), dep(2, 11 * D + 84600 + 2700, 400), pad(3, 40)])
    assert inn.reasons[0]["text"] == "Deposited 400 € in the last 30 days."


def test_session_split_and_night():
    base = 8 * D
    same = score([ev(1, base, local_hour=9), ev(2, base + 3600, local_hour=5)])
    assert same.reasons[1]["text"] == "0 sessions at night in the last 7 days."
    split = score([ev(1, base, local_hour=9), ev(2, base + 3601, local_hour=5)])
    assert split.reasons[1]["text"] == "1 session at night in the last 7 days."
    none = score([ev(1, base, local_hour=6)])
    assert none.reasons[1]["text"] == "0 sessions at night in the last 7 days."


def test_negative_gap_does_not_split():
    r = score([ev(1, 8 * D + 100, local_hour=6), ev(2, 8 * D, local_hour=2)])
    assert r.reasons[1]["text"] == "0 sessions at night in the last 7 days."


def chase(order, start, net=-10):
    return [
        dep(order, start, 100),
        dep(order + 1, start + 100, 100),
        dep(order + 2, start + 200, 100),
        ev(order + 3, start + 3200),
        ev(order + 4, start + 6400),
        ev(order + 5, start + 7200, stake_eur=50, returned_eur=50 + net),
    ]


def test_chase_sessions():
    evs = chase(1, 8 * D) + chase(7, 8 * D + 20000) + chase(13, 8 * D + 40000, net=10)
    assert score(evs).reasons[2]["text"] == "2 loss-chasing sessions in the last 30 days."
    assert score(chase(1, 8 * D)).reasons[2]["text"] == "1 loss-chasing session in the last 30 days."


def test_missing_and_null_fields():
    r = score([ev(1, 8 * D), dep(2, 8 * D + 10, None), ev(3, 8 * D + 20, stake_eur=None, returned_eur=None)])
    assert r.score == 0.0
    assert r.reasons[0]["text"] == "Deposited 0 € in the last 30 days."


def test_empty_events_raises():
    with pytest.raises(ValueError):
        score([])


def test_chase_duration_is_max_minus_min():
    s = 8 * D
    evs = [
        dep(1, s, 100),
        dep(2, s + 100, 100),
        dep(3, s + 200, 100),
        ev(4, s + 3200),
        ev(5, s + 6400),
        ev(6, s + 7300, stake_eur=50, returned_eur=40),
        ev(7, s + 50),
    ]
    assert score(evs).reasons[2]["text"] == "1 loss-chasing session in the last 30 days."


def test_two_deposit_session_is_not_chase():
    s = 8 * D
    evs = [
        dep(1, s, 100),
        dep(2, s + 100, 100),
        ev(3, s + 3200),
        ev(4, s + 6400),
        ev(5, s + 7300, stake_eur=50, returned_eur=40),
    ]
    assert score(evs).reasons[2]["text"] == "0 loss-chasing sessions in the last 30 days."
