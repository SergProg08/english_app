import pickle
import unittest

from worker.codec import deserialize_job, serialize_job
from worker.settings import QUEUE_NAME, WorkerSettings


class JobCodecTest(unittest.TestCase):
    def test_roundtrip_keeps_arq_fields(self):
        payload = {
            "t": None,
            "f": "check_infrastructure",
            "a": [],
            "k": {},
            "et": 1734690000000,
        }

        raw = serialize_job(payload)

        self.assertEqual(raw[:1], b"{")
        self.assertEqual(deserialize_job(raw), payload)

    def test_rejects_pickle_bytes(self):
        raw = pickle.dumps({"f": "check_infrastructure"})

        with self.assertRaises(ValueError):
            deserialize_job(raw)

    def test_worker_uses_json_queue_contract(self):
        self.assertEqual(QUEUE_NAME, "english:arq")
        self.assertIs(WorkerSettings.job_serializer, serialize_job)
        self.assertIs(WorkerSettings.job_deserializer, deserialize_job)
        self.assertEqual(WorkerSettings.queue_name, QUEUE_NAME)
        self.assertEqual(WorkerSettings.health_check_key, "english:worker:health")
        self.assertEqual(WorkerSettings.keep_result, 3600)
