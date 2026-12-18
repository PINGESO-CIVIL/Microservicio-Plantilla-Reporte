"""MS Auditoría simulado para el E2E: valida el contrato y expone lo recibido."""
import json
import re
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

UUID = re.compile(r"^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$", re.I)
EVENTS = []


class Handler(BaseHTTPRequestHandler):
    def _send(self, status, body=b""):
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path == "/_recibidos":
            self._send(200, json.dumps(EVENTS).encode())
        else:
            self._send(404, b"{}")

    def do_POST(self):
        if self.path != "/api/v1/events":
            return self._send(404, b"{}")
        raw = self.rfile.read(int(self.headers.get("Content-Length", "0")))
        try:
            event = json.loads(raw)
        except ValueError:
            return self._send(400, b"{}")
        valid = (
            self.headers.get("Authorization", "").startswith("Bearer ")
            and UUID.match(self.headers.get("X-Request-Id", ""))
            and event.get("request_id") == self.headers.get("X-Request-Id")
            and event.get("service") == "plantilla-reporte"
        )
        if not valid:
            return self._send(400, b"{}")
        EVENTS.append(event)
        self._send(201, b"{}")

    def log_message(self, *args):
        pass


ThreadingHTTPServer(("0.0.0.0", 8080), Handler).serve_forever()
