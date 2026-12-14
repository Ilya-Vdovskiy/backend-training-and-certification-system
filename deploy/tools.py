#!/usr/bin/env python3
"""Container-only database, maintenance, encrypted backup and recovery operations.

All child-process output is captured. Exceptions never include command arguments,
SQL text, connection URLs or inherited credentials.
"""
import argparse
import contextlib
import fcntl
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import re
import shutil
import signal
import subprocess
import sys
import time
import urllib.parse
import urllib.request
import uuid


class OperationError(Exception):
    pass


SNAPSHOT_DIRECTORY = "snapshot"
CORE_COUNT_TABLES = ("organizations", "users", "courses", "layouts", "media_assets", "exam_attempts")
RECOVERY_COUNT_TABLES = CORE_COUNT_TABLES + ("course_assignments", "user_course_progress", "user_sessions",
                                            "collection_versions", "standard_acknowledgments")


def secret(name):
    direct, filename = os.environ.get(name), os.environ.get(name + "_FILE")
    if bool(direct) == bool(filename):
        raise OperationError("exactly one secret value or secret file is required")
    if filename:
        with open(filename, "rb") as source:
            raw = source.read(16385)
        if len(raw) > 16384:
            raise OperationError("secret file exceeds size limit")
        direct = raw.decode("utf-8").rstrip("\r\n")
    if not direct or "\x00" in direct:
        raise OperationError("empty or invalid secret")
    return direct


def run(args, *, env=None, data=None, cwd=None, timeout=900):
    try:
        result = subprocess.run(args, input=data, stdout=subprocess.PIPE,
                                stderr=subprocess.PIPE, env=env, cwd=cwd, timeout=timeout,
                                check=False)
    except (OSError, subprocess.SubprocessError):
        raise OperationError("operation command could not complete") from None
    if result.returncode:
        raise OperationError("operation command failed; no credentials were logged")
    return result.stdout.decode("utf-8")


def identifier(value):
    if not re.fullmatch(r"[a-z][a-z0-9_]{0,62}", value):
        raise OperationError("invalid database or role name")
    return value


def database():
    return identifier(os.environ.get("POSTGRES_DB", "lms"))


def pg_env(role="admin", db=None):
    users = {"admin": os.environ.get("POSTGRES_ADMIN_USER", "lms_admin"),
             "runtime": "lms_runtime", "backup": "lms_backup"}
    result = os.environ.copy()
    # Do not inherit libpq overrides, service definitions or connection URLs.
    for key in list(result):
        if key.startswith("PG"):
            result.pop(key)
    result.update(PGHOST=os.environ.get("POSTGRES_HOST", "postgres"),
                  PGPORT=os.environ.get("POSTGRES_PORT", "5432"),
                  PGUSER=identifier(users[role]), PGDATABASE=identifier(db or database()),
                  PGPASSWORD=secret("POSTGRES_" + role.upper() + "_PASSWORD"),
                  PGSSLMODE="disable", PGCONNECT_TIMEOUT="10")
    return result


def sql(statement, role="admin", db=None):
    return run(["psql", "-X", "-qAt", "--set=ON_ERROR_STOP=1"],
               env=pg_env(role, db), data=statement.encode(), timeout=60).strip()


def literal(value):
    return "'" + value.replace("'", "''") + "'"


def ensure_roles():
    script = ""
    for name, key in (("lms_runtime", "POSTGRES_RUNTIME_PASSWORD"), ("lms_backup", "POSTGRES_BACKUP_PASSWORD")):
        script += (f"DO $$ BEGIN IF NOT EXISTS(SELECT 1 FROM pg_roles WHERE rolname='{name}') "
                   f"THEN CREATE ROLE {name} LOGIN; END IF; END $$;\n"
                   f"ALTER ROLE {name} WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD {literal(secret(key))};\n")
    sql(script)
    grant_access(database())


def grant_access(db):
    admin = identifier(os.environ.get("POSTGRES_ADMIN_USER", "lms_admin"))
    script = "REVOKE CREATE ON SCHEMA public FROM PUBLIC;\n"
    script += f"GRANT CONNECT ON DATABASE {identifier(db)} TO lms_runtime,lms_backup;\n"
    script += "GRANT USAGE ON SCHEMA public TO lms_backup; GRANT SELECT ON ALL TABLES IN SCHEMA public TO lms_backup;\n"
    script += ("DO $$ BEGIN IF to_regclass('public.schema_migrations') IS NOT NULL THEN\n"
               "GRANT USAGE ON SCHEMA public TO lms_runtime;\n"
               "GRANT SELECT ON public.schema_migrations TO lms_runtime;\n"
               "END IF; END $$;\n")
    script += ("DO $$ BEGIN IF EXISTS(SELECT 1 FROM pg_namespace WHERE nspname='lmsapp') THEN\n"
               "GRANT USAGE ON SCHEMA lmsapp TO lms_runtime,lms_backup;\n"
               "REVOKE CREATE ON SCHEMA lmsapp FROM PUBLIC,lms_runtime,lms_backup;\n"
               "GRANT SELECT,INSERT,UPDATE,DELETE ON ALL TABLES IN SCHEMA lmsapp TO lms_runtime;\n"
               "GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA lmsapp TO lms_runtime;\n"
               "GRANT SELECT ON ALL TABLES IN SCHEMA lmsapp TO lms_backup;\n"
               "GRANT SELECT ON ALL SEQUENCES IN SCHEMA lmsapp TO lms_backup;\n"
               f"ALTER DEFAULT PRIVILEGES FOR ROLE {admin} IN SCHEMA lmsapp GRANT SELECT,INSERT,UPDATE,DELETE ON TABLES TO lms_runtime;\n"
               f"ALTER DEFAULT PRIVILEGES FOR ROLE {admin} IN SCHEMA lmsapp GRANT USAGE,SELECT ON SEQUENCES TO lms_runtime;\n"
               f"ALTER DEFAULT PRIVILEGES FOR ROLE {admin} IN SCHEMA lmsapp GRANT SELECT ON TABLES TO lms_backup;\n"
               f"ALTER DEFAULT PRIVILEGES FOR ROLE {admin} IN SCHEMA lmsapp GRANT SELECT ON SEQUENCES TO lms_backup;\n"
               "END IF; END $$;\n")
    sql(script, db=db)


def permissions():
    directories = [("/var/lib/postgresql", 999, 999, 0o700), ("/media", 10001, 10001, 0o700),
                   ("/exports", 10001, 10001, 0o700),
                   ("/status", 0, 0, 0o755), ("/staging", 0, 0, 0o700),
                   ("/repository", 0, 0, 0o700), ("/recovered-media", 0, 0, 0o700),
                   ("/data", 10001, 10001, 0o700), ("/config", 10001, 10001, 0o700),
                   ("/prometheus", 65534, 65534, 0o700), ("/alertmanager", 65534, 65534, 0o700)]
    # Bind mounts can have the same device as the parent. Path.is_mount()
    # misses such mounts and would leave the API with an unwritable volume.
    mounts = {line.split()[4] for line in Path("/proc/self/mountinfo").read_text().splitlines()}
    if any(name not in mounts for name, *_ in directories):
        raise OperationError("a required production volume is not mounted")
    for name, uid, gid, mode in directories:
        path = Path(name)
        os.chown(path, uid, gid)
        os.chmod(path, mode)


def status_path():
    return Path(os.environ.get("OPERATIONS_STATUS_PATH", "/status/backup-status.json"))


def write_status(**updates):
    path = status_path()
    try:
        previous = json.loads(path.read_text())
    except (OSError, ValueError):
        previous = {}
    previous.update(updates)
    temporary = path.with_name(path.name + ".tmp-" + uuid.uuid4().hex)
    temporary.write_text(json.dumps(previous, sort_keys=True) + "\n")
    os.chmod(temporary, 0o644)
    os.replace(temporary, path)


@contextlib.contextmanager
def operation_lock():
    with open(status_path().parent / "operations.lock", "a") as handle:
        try:
            fcntl.flock(handle, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise OperationError("another backup, migration or recovery operation is active") from None
        yield


def maintenance_request(payload=None):
    body = None if payload is None else json.dumps(payload).encode()
    request = urllib.request.Request(os.environ.get("OPERATIONS_URL", "http://api:8080/api/v1/internal/maintenance"),
                                     data=body, headers={"Authorization": "Bearer " + secret("OPERATIONS_TOKEN"),
                                                        "Content-Type": "application/json"},
                                     method="GET" if body is None else "POST")
    try:
        with urllib.request.urlopen(request, timeout=10) as response:
            return json.load(response)
    except (OSError, ValueError):
        raise OperationError("maintenance endpoint unavailable; operation stopped") from None


@contextlib.contextmanager
def maintenance(reason):
    lease = maintenance_request({"action": "pause", "duration_seconds": 900, "reason": reason})
    lease_id = lease.get("lease_id")
    if not lease_id or not lease.get("paused"):
        raise OperationError("maintenance lease was not granted")
    try:
        deadline = time.monotonic() + 120
        while True:
            current = maintenance_request()
            if current.get("lease_id") != lease_id or not current.get("paused"):
                raise OperationError("maintenance lease was lost")
            if current.get("active_mutations") == 0:
                break
            if time.monotonic() >= deadline:
                raise OperationError("active mutations did not drain")
            time.sleep(1)
        yield lease_id
        current = maintenance_request()
        if current.get("lease_id") != lease_id or not current.get("paused") or current.get("active_mutations") != 0:
            raise OperationError("maintenance lease expired before snapshot completion")
    finally:
        maintenance_request({"action": "resume", "lease_id": lease_id})


def digest(path):
    value = hashlib.sha256()
    with path.open("rb") as source:
        for chunk in iter(lambda: source.read(1024 * 1024), b""):
            value.update(chunk)
    return value.hexdigest()


def media_manifest(root):
    files = {}
    for path in sorted(root.rglob("*")):
        if path.is_symlink():
            raise OperationError("media snapshot contains a symbolic link")
        if path.is_file():
            files[path.relative_to(root).as_posix()] = digest(path)
        elif not path.is_dir():
            raise OperationError("media snapshot contains a nonregular file")
    return files


def row_counts(role="backup", db=None, tables=RECOVERY_COUNT_TABLES):
    # Older schemas can be captured before a migration. Count the tables the
    # dump actually contains. Recoveries compare the same set from the manifest.
    known = ", ".join(literal(table) for table in tables if table in RECOVERY_COUNT_TABLES)
    if not known:
        raise OperationError("no recognized tables in recovery manifest")
    existing = sql(f"SELECT tablename FROM pg_tables WHERE schemaname='lmsapp' AND tablename IN ({known});",
                   role, db).splitlines()
    return {table: int(sql(f"SELECT count(*) FROM lmsapp.{table};", role, db)) for table in existing}


def verify_media_links(root, db):
    result = sql("SELECT COALESCE(json_agg(json_build_array(storage_key, size_bytes)), '[]'::json) "
                 "FROM lmsapp.media_assets WHERE storage_key IS NOT NULL;", db=db)
    for key, size in json.loads(result):
        try:
            asset_id = uuid.UUID(key)
        except ValueError:
            raise OperationError("restored database contains an invalid media storage key") from None
        if not asset_id.int or str(asset_id) != key:
            raise OperationError("restored database contains an invalid media storage key")
        path = root / key
        if not path.is_file() or path.is_symlink() or size is not None and path.stat().st_size != size:
            raise OperationError("restored database references missing or incomplete media")


def check_backup_space(stage, media):
    bytes_needed = int(sql("SELECT pg_database_size(current_database());", "backup"))
    for path in media.rglob("*"):
        if path.is_symlink() or not path.is_file() and not path.is_dir():
            raise OperationError("media contains a symbolic link or nonregular file")
        if path.is_file():
            bytes_needed += path.stat().st_size
    repository = Path(os.environ.get("RESTIC_REPOSITORY", "/repository"))
    # A local repository may share the same disk as staging. Allow room for
    # an initial backup with no deduplication as well as the plaintext capture.
    if repository.is_dir() and repository.stat().st_dev == stage.stat().st_dev:
        bytes_needed *= 2
    reserve = positive_env("BACKUP_FREE_RESERVE_BYTES", 1 << 30)
    if shutil.disk_usage(stage).free < bytes_needed + reserve:
        raise OperationError("staging filesystem cannot fit the capture and configured free space reserve")


def restic(*args, cwd=None):
    env = os.environ.copy()
    # Environment config can point to S3/SFTP; passwords stay in mounted files.
    env.pop("RESTIC_PASSWORD", None)
    env["RESTIC_PASSWORD_FILE"] = os.environ["RESTIC_PASSWORD_FILE"]
    for key in ("AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN"):
        if os.environ.get(key + "_FILE"):
            env[key] = secret(key)
    options = []
    if os.environ.get("RESTIC_SFTP_KEY_FILE"):
        key = Path("/tmp/restic-offsite-key")
        key.write_text(Path(os.environ["RESTIC_SFTP_KEY_FILE"]).read_text())
        os.chmod(key, 0o600)
        known = os.environ.get("RESTIC_SFTP_KNOWN_HOSTS_FILE", "/run/secrets/offsite_known_hosts")
        options = ["-o", "sftp.args=-i " + str(key) + " -o UserKnownHostsFile=" + known + " -o StrictHostKeyChecking=yes -o BatchMode=yes"]
    try:
        return run(["restic", *options, *args], env=env, cwd=cwd, timeout=7200)
    finally:
        if os.environ.get("RESTIC_SFTP_KEY_FILE"):
            key.unlink(missing_ok=True)


def repo_init():
    try:
        restic("cat", "config")
    except OperationError:
        # restic init refuses to overwrite an existing repository, including wrong-password cases.
        restic("init")


def backup():
    started = time.monotonic()
    stage = Path("/staging") / SNAPSHOT_DIRECTORY
    if stage.exists():
        shutil.rmtree(stage)
    stage.mkdir(mode=0o700)
    try:
        # Resume before compression/upload/retention: the lease covers only the consistent local capture.
        with maintenance("backup"):
            source = Path(os.environ.get("MEDIA_STORAGE_PATH", "/media"))
            check_backup_space(stage, source)
            captured = int(time.time())
            run(["pg_dump", "--format=custom", "--file=" + str(stage / "database.dump")], env=pg_env("backup"), timeout=600)
            shutil.copytree(source, stage / "media", symlinks=False)
            counts = row_counts()
        manifest = {"format": 1, "created_unix": captured, "database": database(),
                    "database_sha256": digest(stage / "database.dump"),
                    "media": media_manifest(stage / "media"), "row_counts": counts}
        (stage / "manifest.json").write_text(json.dumps(manifest, sort_keys=True) + "\n")
        restic("backup", "--json", "--host", os.environ.get("BACKUP_HOST", "lms-vps"), "--tag", "lms",
               "--time", time.strftime("%Y-%m-%d %H:%M:%S", time.localtime(captured)),
               SNAPSHOT_DIRECTORY, cwd="/staging")
        restic("forget", "--host", os.environ.get("BACKUP_HOST", "lms-vps"), "--tag", "lms", "--group-by", "host,tags",
               "--keep-daily", str(positive_env("BACKUP_KEEP_DAILY", 7)),
               "--keep-weekly", str(positive_env("BACKUP_KEEP_WEEKLY", 4)),
               "--keep-monthly", str(positive_env("BACKUP_KEEP_MONTHLY", 6)), "--prune")
        write_status(last_success_unix=int(time.time()), last_capture_unix=captured,
                     duration_seconds=round(time.monotonic() - started, 3), last_error="")
        return {"backup": "complete", "media_files": len(manifest["media"])}
    except BaseException:
        write_status(last_error="backup_failed", duration_seconds=round(time.monotonic() - started, 3))
        raise
    finally:
        shutil.rmtree(stage, ignore_errors=True)


def positive_env(key, default):
    try:
        value = int(os.environ.get(key, default))
    except ValueError:
        raise OperationError("invalid positive integer configuration: " + key) from None
    if value < 1:
        raise OperationError("configuration must be a positive integer: " + key)
    return value


def verify_manifest(root):
    for name in ("manifest.json", "database.dump", "media"):
        if (root / name).is_symlink():
            raise OperationError("snapshot payload contains a symbolic link")
    if not (root / "media").is_dir():
        raise OperationError("snapshot media directory is missing")
    try:
        manifest = json.loads((root / "manifest.json").read_text())
    except (OSError, ValueError):
        raise OperationError("restored snapshot manifest is missing or invalid") from None
    if manifest.get("format") != 1 or digest(root / "database.dump") != manifest.get("database_sha256"):
        raise OperationError("restored database dump hash mismatch")
    expected = manifest.get("media")
    if not isinstance(expected, dict):
        raise OperationError("invalid restored media manifest")
    for name in expected:
        relative = PurePosixPath(name)
        if relative.is_absolute() or ".." in relative.parts or not relative.parts:
            raise OperationError("unsafe restored media path")
    if media_manifest(root / "media") != expected:
        raise OperationError("restored media file hashes do not match")
    return manifest


def snapshot_payload(root):
    # Restic records an absolute source path in snapshot metadata, but the
    # saved tree has a relative root. Accept both known layouts and the
    # contents-only layout of manually exported snapshots.
    candidates = (root, root / SNAPSHOT_DIRECTORY, root / "staging" / SNAPSHOT_DIRECTORY)
    matches = [path for path in candidates if not path.is_symlink() and (path / "manifest.json").is_file()]
    if len(matches) != 1 or (root / "staging").is_symlink():
        raise OperationError("snapshot payload layout is missing or ambiguous")
    return matches[0]


def snapshot_id(requested):
    if requested != "latest" and not re.fullmatch(r"[a-f0-9]{8,64}", requested):
        raise OperationError("invalid snapshot identifier")
    snapshots = json.loads(restic("snapshots", "--json", "--tag", "lms", "--host", os.environ.get("BACKUP_HOST", "lms-vps")))
    matches = [item for item in snapshots if requested == "latest" or item["id"].startswith(requested)]
    if not matches or requested != "latest" and len(matches) != 1:
        raise OperationError("snapshot was not found or identifier is ambiguous")
    return max(matches, key=lambda item: item["time"])["id"]


def recover(requested="latest", target=None, confirmation=None):
    started = time.monotonic()
    drill = target is None
    db = "lms_restore_" + uuid.uuid4().hex if drill else identifier(target)
    if not drill and (not db.startswith("lms_recovered_") or db == database() or confirmation != "restore:" + db):
        raise OperationError("full recovery requires a new lms_recovered_* database and explicit restore:<database> confirmation")
    root = Path("/staging/restore-" + uuid.uuid4().hex)
    created = False
    copied = False
    complete = False
    media_target = Path("/recovered-media") / db
    try:
        if sql("SELECT count(*) FROM pg_database WHERE datname=" + literal(db) + ";", db="postgres") != "0":
            raise OperationError("recovery target database already exists")
        if not drill and media_target.exists():
            raise OperationError("recovery target media directory already exists")
        restic("restore", snapshot_id(requested), "--target", str(root))
        payload = snapshot_payload(root)
        manifest = verify_manifest(payload)
        counts = manifest.get("row_counts")
        if not isinstance(counts, dict) or not set(CORE_COUNT_TABLES).issubset(counts):
            raise OperationError("restored row count manifest is incomplete")
        sql(f"CREATE DATABASE {db};", db="postgres")
        created = True
        run(["pg_restore", "--exit-on-error", "--single-transaction", "--no-owner", "--no-privileges",
             "--dbname", db, str(payload / "database.dump")], env=pg_env("admin", db), timeout=900)
        if row_counts("admin", db, counts) != counts:
            raise OperationError("restored database row counts do not match manifest")
        verify_media_links(payload / "media", db)
        elapsed = round(time.monotonic() - started, 3)
        if drill:
            write_status(last_restore_test_unix=int(time.time()), last_restore_error="", restore_duration_seconds=elapsed)
            return {"restore_drill": "complete", "media_files": len(manifest["media"]), "duration_seconds": elapsed}
        grant_access(db)
        media_target.mkdir(mode=0o700)
        copied = True
        shutil.copytree(payload / "media", media_target, dirs_exist_ok=True)
        for path in [media_target, *media_target.rglob("*")]:
            os.chown(path, 10001, 10001)
        complete = True
        return {"restore": "prepared", "database": db, "media_directory": str(media_target), "promotion": "manual review required"}
    except BaseException:
        if drill:
            write_status(last_restore_error="restore_drill_failed")
        raise
    finally:
        try:
            if created and (drill or not complete):
                # Only a database created by this request can be removed.
                sql(f"DROP DATABASE {db} WITH (FORCE);", db="postgres")
        finally:
            if copied and not complete:
                shutil.rmtree(media_target, ignore_errors=True)
            shutil.rmtree(root, ignore_errors=True)


def migrate():
    ensure_roles()
    initialized = sql("SELECT to_regclass('lmsapp.users') IS NOT NULL;") == "t"
    if initialized:
        backup()  # A real encrypted pre-migration snapshot; failure stops the migration.
    env = pg_env("admin")
    url = ("postgres://" + urllib.parse.quote(env["PGUSER"], safe="") + ":" +
           urllib.parse.quote(env["PGPASSWORD"], safe="") + "@" + env["PGHOST"] + ":" +
           env["PGPORT"] + "/" + urllib.parse.quote(env["PGDATABASE"], safe="") + "?sslmode=disable")
    def apply():
        run(["migrate", "-path", "/migrations", "-database", url, "up"], env=env)
        ensure_roles()
    if initialized:
        with maintenance("migration"):
            apply()
    else:
        apply()
    return {"migration": "complete"}


def verify_roles():
    if sql("SELECT has_schema_privilege(current_user,'lmsapp','CREATE');", "runtime") != "f":
        raise OperationError("runtime role has forbidden schema creation privilege")
    if sql("SELECT has_database_privilege(current_user,current_database(),'CREATE');", "runtime") != "f":
        raise OperationError("runtime role has forbidden database creation privilege")
    if sql("SELECT bool_and(has_table_privilege(current_user,'lmsapp.users', privilege)) "
           "FROM unnest(ARRAY['SELECT','INSERT','UPDATE','DELETE']) AS role_grants(privilege);", "runtime") != "t":
        raise OperationError("runtime DML grants are missing")
    if sql("SELECT has_table_privilege(current_user,'public.schema_migrations','SELECT') "
           "AND NOT has_table_privilege(current_user,'public.schema_migrations','INSERT,UPDATE,DELETE,TRUNCATE');",
           "runtime") != "t":
        raise OperationError("runtime migration metadata access is not read-only")
    if sql("SELECT has_table_privilege(current_user,'lmsapp.users','INSERT,UPDATE,DELETE,TRUNCATE');", "backup") != "f":
        raise OperationError("backup role has forbidden write privilege")
    return {"roles": "verified"}


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", choices=["permissions", "roles", "verify-roles", "migrate", "repo-init", "backup", "restore-drill", "restore", "status"])
    parser.add_argument("--snapshot", default="latest")
    parser.add_argument("--database")
    parser.add_argument("--confirm")
    args = parser.parse_args(argv)
    try:
        if args.command == "permissions":
            permissions()
            return 0
        with operation_lock():
            if args.command == "status":
                result = json.loads(status_path().read_text()) if status_path().exists() else {}
            elif args.command == "roles":
                ensure_roles(); result = {"roles": "updated"}
            elif args.command == "verify-roles":
                result = verify_roles()
            elif args.command == "migrate":
                result = migrate()
            elif args.command == "repo-init":
                repo_init(); result = {"repository": "ready"}
            elif args.command == "backup":
                result = backup()
            elif args.command == "restore-drill":
                result = recover(args.snapshot)
            else:
                if not args.database:
                    raise OperationError("restore requires --database and --confirm")
                result = recover(args.snapshot, args.database, args.confirm)
            print(json.dumps(result, sort_keys=True))
        return 0
    except OperationError as error:
        print("Operation stopped: " + str(error), file=sys.stderr)
        return 1
    except (KeyboardInterrupt, Exception):
        print("Operation stopped; inspect service health. No credentials were logged.", file=sys.stderr)
        return 1


def interrupted(_signal, _frame):
    raise KeyboardInterrupt


if __name__ == "__main__":
    os.umask(0o077)
    signal.signal(signal.SIGTERM, interrupted)
    signal.signal(signal.SIGINT, interrupted)
    sys.exit(main())
