"""Verify actual ARQ delivery, execution against Postgres, and result retrieval."""

import asyncio
import os

from arq import create_pool
from arq.connections import RedisSettings

from worker.codec import deserialize_job, serialize_job
from worker.settings import QUEUE_NAME


async def main():
    redis = await create_pool(
        RedisSettings.from_dsn(os.environ["REDIS_URL"]),
        job_serializer=serialize_job,
        job_deserializer=deserialize_job,
        default_queue_name=QUEUE_NAME,
    )
    try:
        job = await redis.enqueue_job("check_infrastructure")
        if job is None or await job.result(timeout=60) is not True:
            raise RuntimeError("infrastructure job did not succeed")
        print("ARQ -> worker -> Postgres: OK")
    finally:
        await redis.aclose()


if __name__ == "__main__":
    asyncio.run(main())
