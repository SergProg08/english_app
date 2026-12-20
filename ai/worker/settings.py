"""ARQ lifecycle only; paid providers and product jobs are not connected."""

import logging
import os

import asyncpg
from arq.connections import RedisSettings

from worker.codec import deserialize_job, serialize_job

QUEUE_NAME = "english:arq"


async def startup(ctx):
    ctx["postgres"] = await asyncpg.create_pool(
        os.environ["DATABASE_URL"], min_size=1, max_size=3, command_timeout=5
    )
    logging.getLogger("worker").info("ai-worker started in local mode")


async def shutdown(ctx):
    await ctx["postgres"].close()


async def check_infrastructure(ctx):
    """Side-effect-free smoke job, not an AI simulation."""
    async with ctx["postgres"].acquire() as connection:
        return await connection.fetchval("SELECT 1") == 1


class WorkerSettings:
    functions = [check_infrastructure]
    redis_settings = RedisSettings.from_dsn(os.environ["REDIS_URL"])
    queue_name = QUEUE_NAME
    job_serializer = serialize_job
    job_deserializer = deserialize_job
    on_startup = startup
    on_shutdown = shutdown
    max_jobs = 4
    max_tries = 3
    job_timeout = 30
    keep_result = 3600
    health_check_interval = 5
    health_check_key = "english:worker:health"
