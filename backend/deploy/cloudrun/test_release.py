"""Offline release checks: no Google credentials or production data are used."""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

import yaml

ROOT = Path(__file__).resolve().parent


class CloudRunReleaseTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.work = Path(self.temp.name)
        self.env = dict(os.environ, PROJECT_ID="supay-test", PROJECT_NUMBER="123456789",
                        REGION="southamerica-east1", TAG="abc123", AUTH_HOST="auth.example.com",
                        APP_HOST="app.example.com", API_HOST="api.example.com",
                        OUTPUT_DIR=str(self.work / "rendered"), ENABLE_EMAIL="false",
                        SERVICE_NAME="supay-api", MAX_INSTANCES="3", INGRESS="all")
        for key in ("IMAGE", "PROVISIONING_SERVICE_ACCOUNT", "R2_BUCKET"):
            self.env.pop(key, None)

    def render(self, **overrides):
        return subprocess.run([str(ROOT / "render.sh")], env=dict(self.env, **overrides),
                              capture_output=True, text=True)

    def test_production_contract_in_brazil_and_chile(self):
        for region in ("southamerica-east1", "southamerica-west1"):
            with self.subTest(region=region):
                result = self.render(REGION=region)
                self.assertEqual(result.returncode, 0, result.stderr)
                service = yaml.safe_load((self.work / "rendered/service.yaml").read_text())
                annotations = service["spec"]["template"]["metadata"]["annotations"]
                self.assertEqual(annotations["run.googleapis.com/cpu-throttling"], "false")
                self.assertEqual(annotations["autoscaling.knative.dev/minScale"], "1")
                self.assertEqual(annotations["autoscaling.knative.dev/maxScale"], "3")
                container = service["spec"]["template"]["spec"]["containers"][0]
                env = {entry["name"]: entry.get("value") for entry in container["env"]}
                self.assertEqual(env["CLOUD_PROVISIONING_AUDIENCE"], "https://api.example.com")
                self.assertEqual(env["CLOUD_METRICS_ENABLED"], "false")
                self.assertEqual(container["startupProbe"]["httpGet"]["path"], "/ready")
                job = yaml.safe_load((self.work / "rendered/migrate-job.yaml").read_text())
                migration = job["spec"]["template"]["spec"]["template"]["spec"]["containers"][0]
                database = next(e for e in migration["env"] if e["name"] == "DATABASE_URL")
                self.assertEqual(database["valueFrom"]["secretKeyRef"]["name"], "supay-migration-database-url")
                self.assertEqual(migration["image"], container["image"])

    def test_invalid_configuration_is_rejected_before_yaml_substitution(self):
        for override in ({"TAG": "latest"}, {"AUTH_HOST": "https://auth.example.com"},
                         {"API_HOST": 'api.example.com"\ninjected: true'},
                         {"MAX_INSTANCES": "0"}, {"INGRESS": "public-mistyped"},
                         {"IMAGE": "image:latest"}, {"ENABLE_EMAIL": "true"}):
            with self.subTest(override=override):
                self.assertNotEqual(self.render(**override).returncode, 0)

    def test_private_ingress_remains_available(self):
        result = self.render(INGRESS="internal-and-cloud-load-balancing")
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_optional_email_manifests_and_cleanup(self):
        result = self.render(ENABLE_EMAIL="true", EMAIL_WORKER_URL="https://worker.run.app",
                             SMTP_HOST="smtp.example.com", EMAIL_FROM="invoices@example.com")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertTrue((self.work / "rendered/email-worker.yaml").exists())
        self.assertEqual(self.render().returncode, 0)
        self.assertFalse((self.work / "rendered/email-worker.yaml").exists())

    def mock_gcloud(self):
        executable = self.work / "gcloud"
        executable.write_text('''#!/bin/sh
printf '%s\\n' "$*" >> "$GCLOUD_TEST_LOG"
case "$*" in
 'config get-value account') echo test@example.com ;;
 'config get-value project') echo supay-test ;;
 'secrets versions list '*) echo projects/test/secrets/test/versions/1 ;;
 'secrets get-iam-policy '*) echo roles/secretmanager.secretAccessor ;;
 'run services describe '*) echo https://service.run.app ;;
 'run jobs execute '*) if [ "${FAIL_MIGRATE:-0}" = 1 ]; then exit 1; fi ;;
esac
''')
        executable.chmod(0o755)
        self.env.update(PATH=str(self.work) + os.pathsep + os.environ["PATH"],
                        GCLOUD_TEST_LOG=str(self.work / "gcloud.log"),
                        MANIFEST_DIR=str(self.work / "rendered"), APPLY_GCP="yes")

    def test_failed_migration_never_replaces_the_service(self):
        self.assertEqual(self.render().returncode, 0)
        self.mock_gcloud()
        result = subprocess.run([str(ROOT / "deploy.sh")], env=dict(self.env, FAIL_MIGRATE="1"),
                                capture_output=True, text=True)
        self.assertNotEqual(result.returncode, 0)
        calls = (self.work / "gcloud.log").read_text()
        self.assertIn("run jobs execute supay-migrate", calls)
        self.assertNotIn("run services replace", calls)
        self.assertNotIn("add-iam-policy-binding supay-api", calls)

    def test_release_orders_migrations_before_service_and_public_invocation(self):
        self.assertEqual(self.render().returncode, 0)
        self.mock_gcloud()
        result = subprocess.run([str(ROOT / "deploy.sh")], env=self.env, capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stderr)
        calls = (self.work / "gcloud.log").read_text()
        self.assertLess(calls.index("run jobs execute"), calls.index("run services replace"))
        self.assertLess(calls.index("run services replace"), calls.index("run services add-iam-policy-binding"))
        self.assertIn("supay-migration-database-url", calls)
        self.assertNotIn("supay-backend-secret", calls)


if __name__ == "__main__":
    unittest.main()
