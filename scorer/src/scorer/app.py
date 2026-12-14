import logging
from collections.abc import Callable
from typing import Annotated

from fastapi import Depends, FastAPI, HTTPException
from pydantic import BaseModel

from scorer import baseline
from scorer.events import load_events

log = logging.getLogger("scorer")
app = FastAPI(title="ante-scorer")


class ScoreRequest(BaseModel):
    operator_code: str
    player_id: str


def get_loader() -> Callable[[str, str], list[dict]]:
    return load_events


@app.get("/healthz")
def healthz() -> dict[str, str | None]:
    return {"status": "ok", "model_version": baseline.MODEL_VERSION}


@app.post("/score")
def score(body: ScoreRequest, loader: Annotated[Callable[[str, str], list[dict]], Depends(get_loader)]) -> dict:
    try:
        events = loader(body.operator_code, body.player_id)
    except Exception as err:
        log.warning("events read failed: %s", type(err).__name__)
        raise HTTPException(status_code=503, detail="database unavailable") from None
    if not events:
        raise HTTPException(status_code=404, detail="no events")
    r = baseline.score(events)
    return {
        "score": r.score,
        "reasons": r.reasons,
        "model_version": baseline.MODEL_VERSION,
        "last_event_order": r.last_event_order,
    }
