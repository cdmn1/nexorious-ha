#!/usr/bin/env python3
"""Read-only, Home Assistant Ingress-friendly browser for Nexorious backups."""
import os
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import quote, urlsplit

BACKUP_DIR = "/data/storage/backups"


class BackupHandler(SimpleHTTPRequestHandler):
    server_version = "NexoriousBackupBrowser/1.0"

    def __init__(self, *args, **kwargs):
        super().__init__(*args, directory=BACKUP_DIR, **kwargs)

    def translate_path(self, path):
        candidate = super().translate_path(path)
        resolved = os.path.realpath(candidate)
        root = os.path.realpath(BACKUP_DIR)
        try:
            if os.path.commonpath((root, resolved)) != root:
                return root
        except ValueError:
            return root
        return resolved

    def end_headers(self):
        path = self.translate_path(urlsplit(self.path).path)
        if os.path.isfile(path):
            filename = os.path.basename(path)
            self.send_header(
                "Content-Disposition",
                "attachment; filename*=UTF-8''" + quote(filename),
            )
        self.send_header("X-Content-Type-Options", "nosniff")
        self.send_header("Cache-Control", "no-store")
        super().end_headers()

    def log_message(self, fmt, *args):
        print("[nexorious-backups] " + (fmt % args), flush=True)


if __name__ == "__main__":
    os.makedirs(BACKUP_DIR, exist_ok=True)
    server = ThreadingHTTPServer(("0.0.0.0", 8001), BackupHandler)
    server.daemon_threads = True
    print("[nexorious-backups] Read-only backup browser listening on port 8001", flush=True)
    server.serve_forever()
