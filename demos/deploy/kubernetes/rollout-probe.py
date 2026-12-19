import base64
import concurrent.futures
import itertools
import json
import os
import socket
import time
import urllib.request
import uuid
from pathlib import Path


def open_websocket(address):
    conn = socket.create_connection((address, 8000), timeout=4)
    try:
        key = base64.b64encode(os.urandom(16)).decode()
        request = (
            "GET /v1/todos/sync HTTP/1.1\r\n"
            "Host: todo-api\r\n"
            "Connection: Upgrade\r\n"
            "Upgrade: websocket\r\n"
            f"Sec-WebSocket-Key: {key}\r\n"
            "Sec-WebSocket-Version: 13\r\n\r\n"
        )
        conn.sendall(request.encode())
        response = b""
        while b"\r\n\r\n" not in response:
            chunk = conn.recv(1024)
            if not chunk or len(response) >= 8192:
                raise RuntimeError("incomplete WebSocket response")
            response += chunk
        if not response.startswith(b"HTTP/1.1 101 "):
            raise RuntimeError(f"WebSocket upgrade failed on {address}")
        conn.settimeout(0.5)
        return conn
    except BaseException:
        conn.close()
        raise


def main():
    old_api_ips = os.environ["OLD_API_IPS"].split(",")
    prefix = os.environ["PROBE_NAME"] + "-"
    stop_file = Path("/tmp/stop")
    deadline = time.monotonic() + 360
    sequence = itertools.count()

    def stopping():
        return stop_file.exists() or time.monotonic() >= deadline

    def write_todos():
        successful = failed = 0
        while not stopping():
            title = prefix + str(next(sequence))
            request = urllib.request.Request(
                "http://todo-api:8000/v1/todos/create",
                json.dumps({"title": title}).encode(),
                {"Content-Type": "application/json"},
            )
            try:
                with urllib.request.urlopen(request, timeout=3) as response:
                    todo = json.load(response)
                uuid.UUID(todo["id"])
                if todo["title"] != title:
                    raise ValueError("unexpected Todo title")
                successful += 1
            except (OSError, ValueError, KeyError) as exc:
                failed += 1
                print(f"WRITE_ERROR {exc}", flush=True)
            time.sleep(0.08)
        return successful, failed

    def wait_for_stream_close(ip, conn):
        with conn:
            while not stopping():
                try:
                    if not conn.recv(1024):
                        print(f"STREAM_CLOSED {ip}", flush=True)
                        return True
                except TimeoutError:
                    continue
                except ConnectionResetError:
                    print(f"STREAM_CLOSED {ip}", flush=True)
                    return True
        return False

    streams = [(ip, open_websocket(ip)) for ip in old_api_ips]
    with concurrent.futures.ThreadPoolExecutor(max_workers=len(streams) + 3) as pool:
        stream_results = [pool.submit(wait_for_stream_close, ip, conn) for ip, conn in streams]
        load_results = [pool.submit(write_todos) for _ in range(3)]
        print("LOAD_READY", flush=True)
        counts = [result.result() for result in load_results]
        successes = sum(count[0] for count in counts)
        failures = sum(count[1] for count in counts)
        streams_closed = sum(result.result() for result in stream_results)
    summary = {
        "successful_writes": successes,
        "failed_writes": failures,
        "closed_streams": streams_closed,
        "expected_streams": len(streams),
    }
    print("RESULT " + json.dumps(summary), flush=True)
    return int(failures != 0 or successes < 20 or streams_closed != len(streams))


if __name__ == "__main__":
    raise SystemExit(main())
