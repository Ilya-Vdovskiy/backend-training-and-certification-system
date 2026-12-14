#!/usr/bin/env python3
"""Prepare and operate the single-VPS stack using an explicit production env file.

Inherited Make/.env variables never participate in Compose interpolation.
"""
import argparse
import json
import os
from pathlib import Path
import re
import secrets
import shlex
import stat
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
COMPOSE = ROOT / "deploy/compose.production.yaml"
SECRET_NAMES = ("postgres_admin_password", "postgres_runtime_password", "postgres_backup_password",
                "auth_token_key", "metrics_token", "operations_token", "restic_password", "bootstrap_password")


class ProductionError(Exception):
    pass


def clean_environment(source=None):
    source = os.environ if source is None else source
    exact = {"PATH", "HOME", "USER", "LOGNAME", "SSH_AUTH_SOCK", "LANG", "LC_ALL", "TERM", "TMPDIR"}
    return {key: value for key, value in source.items()
            if key in exact or key.startswith(("DOCKER_", "XDG_"))}


def read_env(path):
    result = {}
    for line in path.read_text().splitlines():
        line = line.strip()
        if not line or line.startswith("#"):
            continue
        key, separator, value = line.partition("=")
        if not separator or not re.fullmatch(r"[A-Z][A-Z0-9_]*", key):
            raise ProductionError("production env file must contain simple KEY=value lines")
        if value.startswith(("'", '"')):
            parsed = shlex.split(value, comments=True)
            if len(parsed) != 1:
                raise ProductionError("invalid quoted production configuration")
            value = parsed[0]
        if "${" in value or "$(" in value or "`" in value:
            raise ProductionError("production env values must not contain shell interpolation")
        result[key] = value
    return result


def compose(env_file, arguments, *, overrides=None, capture=False):
    environment = clean_environment()
    environment.update(overrides or {})
    command = ["docker", "compose", "--env-file", str(env_file), "-f", str(COMPOSE)]
    for overlay in read_env(env_file).get("COMPOSE_OVERLAYS", "").split(","):
        if overlay.strip():
            overlay_path=Path(overlay.strip())
            if not overlay_path.is_absolute(): overlay_path=COMPOSE.parent / overlay_path
            if not overlay_path.is_file(): raise ProductionError("Compose overlay file is missing")
            command.extend(["-f", str(overlay_path)])
    command.extend(arguments)
    try:
        result = subprocess.run(command, cwd=ROOT, env=environment, check=False,
                                stdout=subprocess.PIPE if capture else None,
                                stderr=subprocess.PIPE if capture else None, text=True)
    except OSError:
        raise ProductionError("Docker Compose is unavailable") from None
    if result.returncode:
        raise ProductionError("Docker Compose command failed; the operation stopped")
    return result.stdout if capture else ""


def secrets_directory(config):
    path = Path(config.get("SECRETS_DIR", "./secrets"))
    return path if path.is_absolute() else COMPOSE.parent / path


def init_secrets(config):
    directory = secrets_directory(config)
    if directory.is_symlink():
        raise ProductionError("secrets directory must not be a symbolic link")
    directory.mkdir(mode=0o700, parents=True, exist_ok=True)
    os.chmod(directory, 0o700)
    created = 0
    for name in SECRET_NAMES:
        path = directory / name
        try:
            descriptor = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o444)
        except FileExistsError:
            if not path.is_file() or path.is_symlink():
                raise ProductionError("an existing secret is not a regular file")
            continue
        with os.fdopen(descriptor, "w") as output:
            output.write(secrets.token_urlsafe(36) + "\n")
            os.fchmod(output.fileno(), 0o444)
        created += 1
    print(json.dumps({"secrets_created": created, "existing_secrets": "preserved", "values": "not displayed"}))


def validate_live(config):
    domain = config.get("LMS_DOMAIN", "")
    if (not re.fullmatch(r"[a-zA-Z0-9](?:[a-zA-Z0-9.-]*[a-zA-Z0-9])?", domain)
            or "." not in domain or domain.endswith((".example.com", ".example.org", ".test", ".localhost"))
            or domain in {"example.com", "example.org", "localhost"}):
        raise ProductionError("up requires a real DNS domain without scheme, path or port")
    release = config.get("RELEASE_TAG", "")
    if not re.fullmatch(r"[a-f0-9]{7,40}", release):
        raise ProductionError("up requires an immutable 7–40 character Git commit release tag")
    directory = secrets_directory(config)
    if stat.S_IMODE(directory.stat().st_mode) != 0o700:
        raise ProductionError("secrets directory must have mode 0700")
    for name in SECRET_NAMES:
        path = directory / name
        if path.is_symlink() or not path.is_file() or not 32 <= path.stat().st_size <= 16384:
            raise ProductionError("a required secret file is missing or invalid")
        if stat.S_IMODE(path.stat().st_mode) != 0o444:
            raise ProductionError("secret files must have mode 0444 inside the protected 0700 directory")


def tool(env_file, command, *arguments):
    service = "backup" if command == "backup" else "tools"
    return compose(env_file, ["--profile", "tools", "run", "--rm", "--no-deps", service, command, *arguments])


def prepare_env(path):
    if path.exists():
        return
    path.parent.mkdir(parents=True, exist_ok=True)
    source = (ROOT / "deploy/.env.example").read_text()
    result = subprocess.run(["git", "rev-parse", "--short=12", "HEAD"], cwd=ROOT,
                            stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True, check=False)
    if result.returncode == 0:
        source = source.replace("RELEASE_TAG=sample-0000000", "RELEASE_TAG=" + result.stdout.strip())
    descriptor = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(descriptor, "w") as target:
        target.write(source)
    print("Production configuration prepared; set the real domain before up.")


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--env-file", type=Path, default=ROOT / "deploy/.env.production")
    parser.add_argument("command", choices=["prepare", "init-secrets", "config", "build", "up", "migrate", "repo-init", "backup", "restore-drill", "restore", "verify-roles", "bootstrap", "monitoring", "rollback-plan", "rollback-image", "status"])
    parser.add_argument("--snapshot", default="latest")
    parser.add_argument("--database")
    parser.add_argument("--confirm")
    parser.add_argument("--release")
    args = parser.parse_args(argv)
    path = args.env_file.resolve()
    try:
        if args.command in {"prepare", "init-secrets"}:
            prepare_env(path)
        if not path.is_file():
            raise ProductionError("production env file is missing; run prepare first")
        config = read_env(path)
        if args.command in {"prepare", "init-secrets"}:
            init_secrets(config)
        elif args.command == "config":
            compose(path, ["--profile", "tools", "--profile", "monitoring", "config", "--quiet"])
            print("Production Compose configuration is valid; secret contents were not displayed.")
        elif args.command == "build":
            compose(path, ["build", "api", "web", "tools"])
        elif args.command == "up":
            validate_live(config)
            compose(path, ["up", "-d", "--wait", "--wait-timeout", "120", "postgres"])
            tool(path, "repo-init")
            # Existing API remains running while tools captures the pre-migration encrypted backup.
            compose(path, ["run", "--rm", "--no-deps", "migrate"])
            compose(path, ["up", "-d", "--no-deps", "--wait", "--wait-timeout", "120", "api", "web"])
            compose(path, ["up", "-d", "--no-deps", "--wait", "--wait-timeout", "120", "caddy"])
        elif args.command == "migrate":
            validate_live(config)
            tool(path, "repo-init")
            compose(path, ["run", "--rm", "--no-deps", "migrate"])
        elif args.command in {"repo-init", "backup", "verify-roles", "status"}:
            tool(path, args.command)
        elif args.command == "restore-drill":
            tool(path, "restore-drill", "--snapshot", args.snapshot)
        elif args.command == "restore":
            if not args.database or args.confirm != "restore:" + args.database:
                raise ProductionError("restore requires --database lms_recovered_NAME --confirm restore:lms_recovered_NAME")
            tool(path, "restore", "--snapshot", args.snapshot, "--database", args.database, "--confirm", args.confirm)
        elif args.command == "bootstrap":
            validate_live(config)
            compose(path, ["--profile", "tools", "run", "--rm", "--no-deps", "bootstrap"])
        elif args.command == "monitoring":
            validate_live(config)
            compose(path, ["--profile", "monitoring", "up", "-d", "--no-deps", "--wait",
                           "--wait-timeout", "120", "prometheus", "alertmanager"])
        elif args.command == "rollback-plan":
            print("Image rollback keeps the current database and media. Review DB compatibility, then run rollback-image --release OLD_COMMIT --confirm compatible:OLD_COMMIT. Down migrations are not run. If incompatible, roll forward or restore into a new database and media directory for review.")
        elif args.command == "rollback-image":
            if not args.release or not re.fullmatch(r"[a-f0-9]{7,40}", args.release) or args.confirm != "compatible:" + args.release:
                raise ProductionError("rollback requires an immutable old release and explicit compatible:<release> confirmation")
            validate_live(config)
            compose(path, ["up", "-d", "--no-deps", "--pull", "never", "--wait", "--wait-timeout", "120", "api", "web"], overrides={"RELEASE_TAG": args.release})
        return 0
    except ProductionError as error:
        print("Production operation stopped: " + str(error), file=sys.stderr)
        return 1
    except (OSError, ValueError):
        print("Production operation stopped: configuration or secret file is invalid.", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
