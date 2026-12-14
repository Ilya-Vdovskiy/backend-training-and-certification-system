#!/usr/bin/env python3
"""Read-only readiness and offsite freshness check for a separate monitor."""

import argparse
from datetime import datetime, timezone
import json
import os
import subprocess
from urllib.parse import urlsplit
from urllib.request import HTTPRedirectHandler, build_opener


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def readiness_status(url):
    with build_opener(NoRedirect).open(url, timeout=10) as response:
        return "ok" if response.status == 204 else "unexpected_response"


def snapshot_age(host):
    # Read-only credentials can inspect snapshots without creating locks.
    result = subprocess.run(
        ["restic", "--no-lock", "snapshots", "--json", "--tag=lms", "--host=" + host],
        capture_output=True, check=True, text=True, timeout=60,
    )
    snapshots = json.loads(result.stdout)
    latest = max(datetime.fromisoformat(snapshot["time"]) for snapshot in snapshots)
    return int((datetime.now(timezone.utc) - latest).total_seconds())


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--readiness-url", required=True)
    parser.add_argument("--backup-host", required=True)
    parser.add_argument("--max-age-seconds", type=int, default=90000)
    args = parser.parse_args(argv)
    url = urlsplit(args.readiness_url)
    if (url.scheme != "https" or not url.hostname or url.username or url.password or url.query or url.fragment
            or url.path != "/api/v1/readyz"):
        parser.error("readiness URL must be an HTTPS /api/v1/readyz endpoint without credentials or parameters")
    if args.max_age_seconds < 1:
        parser.error("maximum backup age must be positive")

    report = {}
    try:
        report["readiness"] = readiness_status(args.readiness_url)
    except OSError:
        report["readiness"] = "unavailable"
    repository = os.environ.get("RESTIC_REPOSITORY", "")
    if repository.startswith(("s3:https://", "sftp:")):
        try:
            age = snapshot_age(args.backup_host)
            report["backup_age_seconds"] = age
            report["offsite"] = "ok" if 0 <= age < args.max_age_seconds else "stale_or_clock_skew"
        except (OSError, ValueError, KeyError, TypeError, subprocess.SubprocessError):
            report["offsite"] = "unavailable"
    else:
        report["offsite"] = "configure_remote_repository"
    # Keep diagnostics independent of provider messages and credentials.
    print(json.dumps(report, sort_keys=True))
    return int(report["readiness"] != "ok" or report["offsite"] != "ok")


if __name__ == "__main__":
    raise SystemExit(main())
