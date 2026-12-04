import itertools
import random

from locust import HttpUser, task, constant_throughput

device_counter = itertools.count(1)


class IoTDevice(HttpUser):
    wait_time = constant_throughput(5)

    def on_start(self):
        self.device_id = f"locust-device-{next(device_counter)}"

    @task
    def send_metric(self):
        anomaly = random.random() < 0.05

        if anomaly:
            cpu = random.uniform(90, 99)
            rps = random.uniform(2000, 3000)
        else:
            cpu = random.uniform(38, 46)
            rps = random.uniform(480, 560)

        payload = {
            "device_id": self.device_id,
            "cpu": round(cpu, 2),
            "rps": round(rps, 2)
        }

        with self.client.post(
            "/ingest",
            json=payload,
            name="/ingest",
            timeout=5,
            catch_response=True
        ) as response:
            if response.status_code != 200:
                response.failure(
                    f"HTTP {response.status_code}"
                )
            else:
                try:
                    data = response.json()
                    if "anomaly" not in data:
                        response.failure("Invalid analysis")
                except ValueError:
                    response.failure("Invalid JSON")
