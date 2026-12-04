import unittest
from unittest.mock import AsyncMock, MagicMock

from worker.settings import check_infrastructure


class InfrastructureJobTest(unittest.IsolatedAsyncioTestCase):
    async def test_database_result(self):
        connection = AsyncMock()
        connection.fetchval.return_value = 1
        pool = MagicMock()
        pool.acquire.return_value.__aenter__ = AsyncMock(return_value=connection)
        pool.acquire.return_value.__aexit__ = AsyncMock(return_value=False)
        self.assertTrue(await check_infrastructure({"postgres": pool}))
        connection.fetchval.assert_awaited_once_with("SELECT 1")
