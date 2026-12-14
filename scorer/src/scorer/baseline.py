import math
from dataclasses import dataclass

MODEL_VERSION = "baseline-rule-v0"

_DAY_S = 86400
_GAP_S = 3600
_THRESHOLD = 2000
_MIN_DAY = 7
_CHASE_S = 7200
_CHASE_DEPOSITS = 3


@dataclass(frozen=True)
class Result:
    score: float | None
    reasons: list[dict]
    last_event_order: int


def _num(e: dict, key: str) -> float:
    return e.get(key) or 0


def _sessions(events: list[dict]) -> list[list[dict]]:
    out: list[list[dict]] = []
    prev = None
    for e in events:
        t = e["seconds_from_first_event"]
        if prev is None or t - prev > _GAP_S:
            out.append([])
        out[-1].append(e)
        prev = t
    return out


def _plural(n: int) -> str:
    return "session" if n == 1 else "sessions"


def score(events: list[dict]) -> Result:
    if not events:
        raise ValueError("events must not be empty")
    last_day = max(e["seconds_from_first_event"] for e in events) // _DAY_S
    last_order = events[-1]["event_order"]
    if last_day < _MIN_DAY:
        return Result(None, [], last_order)

    dep30 = 0
    night = chase = 0
    for s in _sessions(events):
        start = s[0]["seconds_from_first_event"]
        day = start // _DAY_S
        if day > last_day - 30:
            dep30 += sum(_num(e, "payment_amount_eur") for e in s if e["event_type"] == "DEPOSIT")
        if day > last_day - 7 and 0 <= (s[0].get("local_hour") if s[0].get("local_hour") is not None else -1) <= 5:
            night += 1
        deposits = sum(e["event_type"] == "DEPOSIT" for e in s)
        net = sum(_num(e, "returned_eur") - _num(e, "stake_eur") for e in s)
        if (
            day > last_day - 30
            and max(e["seconds_from_first_event"] for e in s) - min(e["seconds_from_first_event"] for e in s)
            >= _CHASE_S
            and deposits >= _CHASE_DEPOSITS
            and net < 0
        ):
            chase += 1

    eur = f"{math.floor(dep30 + 0.5):,}"
    reasons = [
        {"code": "deposits_30d", "weight": 1, "text": f"Deposited {eur} € in the last 30 days."},
        {"code": "night_sessions_7d", "weight": 0, "text": f"{night} {_plural(night)} at night in the last 7 days."},
        {
            "code": "chase_sessions_30d",
            "weight": 0,
            "text": f"{chase} loss-chasing {_plural(chase)} in the last 30 days.",
        },
    ]
    return Result(round(dep30 / (dep30 + _THRESHOLD), 4), reasons, last_order)
