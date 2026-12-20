"""Run on the Pi with localhost ports 23374 and 23375 forwarded over SSH."""
import base64
import hashlib
import http.client
import http.server
import json
import os
from contextlib import closing
from pathlib import Path
import secrets
import tempfile
import time
from urllib.parse import parse_qs, urlencode, urlsplit

API = "http://127.0.0.1:23374"
REDIRECT = "http://127.0.0.1:23375/callback"
DIR = Path.home() / ".local/state/bpr"


def post(path, fields, register=False):
    body = json.dumps(fields) if register else urlencode(fields)
    content = "application/json" if register else "application/x-www-form-urlencoded"
    with closing(http.client.HTTPConnection("127.0.0.1", 23374, timeout=10)) as conn:
        conn.request("POST", path, body, {"Content-Type": content})
        response = conn.getresponse()
        if response.status not in (200, 201):
            raise SystemExit(f"{path} returned HTTP {response.status}")
        return json.load(response)


class Callback(http.server.BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def do_GET(self):
        url = urlsplit(self.path)
        params = parse_qs(url.query)
        if url.path != "/callback" or params.get("state") != [self.server.state]:
            self.send_error(400)
            return
        self.server.code = params.get("code", [""])[0]
        if not self.server.code:
            error = params.get("error", ["unknown"])[0]
            if error in ("access_denied", "invalid_scope", "server_error", "invalid_request", "temporarily_unavailable"):
                print("OAuth callback error:", error)
        self.send_response(200)
        self.send_header("Cache-Control", "no-store")
        self.send_header("Referrer-Policy", "no-referrer")
        self.end_headers()
        self.wfile.write(b"Return to your terminal to check the result.")


def main():
    os.umask(0o077)
    DIR.mkdir(parents=True, exist_ok=True)
    verifier = secrets.token_urlsafe(48)
    challenge = base64.urlsafe_b64encode(hashlib.sha256(verifier.encode()).digest()).decode().rstrip("=")
    with http.server.HTTPServer(("127.0.0.1", 23375), Callback) as server:
        server.timeout = 1
        server.state = secrets.token_urlsafe(32)
        server.code = None
        client = post("/oauth/register", dict(
            client_name="BPR Read", redirect_uris=[REDIRECT], scope="read",
            grant_types=["authorization_code"], response_types=["code"],
            token_endpoint_auth_method="none"), register=True)["client_id"]
        params = dict(client_id=client, redirect_uri=REDIRECT, state=server.state,
                      scope="read", response_type="code", code_challenge=challenge,
                      code_challenge_method="S256")
        print("Open in the browser on the SSH client and approve read only:", flush=True)
        print(API + "/oauth/authorize?" + urlencode(params), flush=True)
        until = time.monotonic() + 180
        while server.code is None and time.monotonic() < until:
            server.handle_request()
        if not server.code:
            raise SystemExit("Timed out." if server.code is None else "Authorization failed.")
    token = post("/oauth/token", dict(client_id=client, code=server.code,
                 grant_type="authorization_code", redirect_uri=REDIRECT,
                 code_verifier=verifier))["access_token"]
    info = post("/oauth/introspect", dict(token=token, token_type_hint="access_token"))
    if info.get("active") is not True or info.get("scope") != "read":
        raise SystemExit("Read-only scope not confirmed. No token saved.")
    with tempfile.NamedTemporaryFile(mode="w", dir=DIR, delete=False) as f:
        f.write(token)
    os.replace(f.name, DIR / "beeper.token")
    print("BPR read-only token verified and saved.")


if __name__ == "__main__":
    main()
