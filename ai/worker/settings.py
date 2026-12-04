"""ARQ lifecycle only; paid providers and product jobs are not connected."""

import logging
import os

import asyncpg
from arq.connections import RedisSettings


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
    on_startup = startup
    on_shutdown = shutdown
    max_jobs = 4
    max_tries = 3
    job_timeout = 30
    health_check_interval = 5
    health_check_key = "english:worker:health"
