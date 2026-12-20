"""JSON codec for ARQ jobs. Go and Python share this wire format."""

import json


def serialize_job(data):
    return json.dumps(data, separators=(",", ":"), ensure_ascii=False).encode("utf-8")


def deserialize_job(raw):
    try:
        payload = json.loads(raw.decode("utf-8"))
    except (UnicodeDecodeError, json.JSONDecodeError) as exc:
        raise ValueError("ARQ payload must be JSON") from exc

    if not isinstance(payload, dict):
        raise ValueError("ARQ payload must be an object")

    return payload
