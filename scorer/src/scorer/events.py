import psycopg


def load_events(operator_code: str, player_id: str) -> list[dict]:
    with psycopg.connect("") as conn:
        rows = conn.execute(
            "SELECT payload FROM events WHERE operator_code = %s AND player_id = %s ORDER BY event_order",
            (operator_code, player_id),
        ).fetchall()
    return [r[0] for r in rows]
