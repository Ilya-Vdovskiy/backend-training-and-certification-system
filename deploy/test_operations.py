import contextlib
import importlib.util
import io
import json
import os
from pathlib import Path
import stat
import subprocess
import tempfile
import unittest
from unittest import mock

ROOT = Path(__file__).resolve().parents[1]


def module(name, path):
    spec = importlib.util.spec_from_file_location(name, path)
    result = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(result)
    return result


tools = module("lms_tools", ROOT / "deploy/tools.py")
production = module("lms_production", ROOT / "scripts/production.py")


class ProductionTests(unittest.TestCase):
    def test_make_exports_cannot_override_production_or_docker_compose(self):
        inherited = {"PATH": "/usr/bin", "HOME": "/tmp/operator", "POSTGRES_USER": "development",
                     "POSTGRES_PASSWORD": "private", "AUTH_TOKEN_KEY": "private", "RELEASE_TAG": "latest",
                     "COMPOSE_FILE": "development.yaml", "COMPOSE_PROJECT_NAME": "development",
                     "RESTIC_REPOSITORY": "wrong", "DOCKER_HOST": "unix:///var/run/docker.sock"}
        clean = production.clean_environment(inherited)
        self.assertEqual(set(clean), {"PATH", "HOME", "DOCKER_HOST"})

    def test_secret_initialization_is_private_idempotent_and_does_not_print_values(self):
        with tempfile.TemporaryDirectory() as temporary:
            folder = Path(temporary) / "secrets"
            with contextlib.redirect_stdout(io.StringIO()) as output:
                production.init_secrets({"SECRETS_DIR": str(folder)})
                original = {path.name: path.read_bytes() for path in folder.iterdir()}
                production.init_secrets({"SECRETS_DIR": str(folder)})
            self.assertEqual(stat.S_IMODE(folder.stat().st_mode), 0o700)
            self.assertEqual(original, {path.name: path.read_bytes() for path in folder.iterdir()})
            for path in folder.iterdir():
                self.assertEqual(stat.S_IMODE(path.stat().st_mode), 0o444)
                self.assertNotIn(path.read_text().strip(), output.getvalue())

    def test_sample_domain_cannot_start_production(self):
        with self.assertRaises(production.ProductionError):
            production.validate_live({"LMS_DOMAIN": "training.example.com", "RELEASE_TAG": "abc12345"})

    def test_env_parser_never_evaluates_shell_text(self):
        with tempfile.TemporaryDirectory() as temporary:
            path = Path(temporary) / "environment"
            path.write_text("LMS_DOMAIN=$(touch /tmp/forbidden)\n")
            with self.assertRaises(production.ProductionError):
                production.read_env(path)


class ToolsTests(unittest.TestCase):
    def test_subprocess_failure_never_exposes_dsn_or_sql(self):
        result = subprocess.CompletedProcess([], 1, b"", b"password=private")
        with mock.patch.object(tools.subprocess, "run", return_value=result):
            with self.assertRaises(tools.OperationError) as error:
                tools.run(["migrate", "postgres://user:private@host/database"], data=b"ALTER ROLE x PASSWORD 'private'")
        self.assertNotIn("private", str(error.exception))
        self.assertNotIn("postgres://", str(error.exception))

    def test_failed_snapshot_always_resumes_its_own_lease(self):
        granted = {"lease_id": "own-lease", "paused": True, "active_mutations": 0}
        with mock.patch.object(tools, "maintenance_request", side_effect=[granted, granted, {"paused": False}]) as request:
            with self.assertRaises(tools.OperationError):
                with tools.maintenance("backup"):
                    raise tools.OperationError("snapshot failed")
        self.assertEqual(request.call_args.args[0], {"action": "resume", "lease_id": "own-lease"})

    def test_expired_capture_is_rejected_and_lease_resumed(self):
        granted = {"lease_id": "own-lease", "paused": True, "active_mutations": 0}
        with mock.patch.object(tools, "maintenance_request", side_effect=[granted, granted, {"paused": False}, {"paused": False}]) as request:
            with self.assertRaises(tools.OperationError):
                with tools.maintenance("backup"):
                    pass
        self.assertEqual(request.call_args.args[0]["action"], "resume")

    def test_manifest_detects_media_corruption_and_unsafe_paths(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            (root / "media").mkdir()
            (root / "database.dump").write_bytes(b"database")
            (root / "media/asset").write_bytes(b"asset")
            manifest = {"format": 1, "database_sha256": tools.digest(root / "database.dump"),
                        "media": tools.media_manifest(root / "media")}
            (root / "manifest.json").write_text(json.dumps(manifest))
            self.assertEqual(tools.verify_manifest(root), manifest)
            (root / "media/asset").write_bytes(b"changed")
            with self.assertRaises(tools.OperationError):
                tools.verify_manifest(root)
            manifest["media"] = {"../outside": "hash"}
            (root / "manifest.json").write_text(json.dumps(manifest))
            with self.assertRaises(tools.OperationError):
                tools.verify_manifest(root)

    def test_full_restore_cannot_overwrite_main_or_an_unconfirmed_database(self):
        for db, confirm in (("lms", "restore:lms"), ("lms_recovered_one", None), ("lms_restore_other", "restore:lms_restore_other")):
            with self.subTest(database=db):
                with self.assertRaises(tools.OperationError):
                    tools.recover("latest", db, confirm)

    def test_secret_files_and_environment_are_mutually_exclusive(self):
        with mock.patch.dict(os.environ, {"TEST_SECRET": "private", "TEST_SECRET_FILE": "/never/read"}, clear=True):
            with self.assertRaises(tools.OperationError):
                tools.secret("TEST_SECRET")


if __name__ == "__main__":
    unittest.main()
