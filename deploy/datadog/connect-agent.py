#!/usr/bin/env python3
"""Connect an existing Docker Agent and install only Supay's PostgreSQL check."""

import argparse
import json
import subprocess
import tempfile
from pathlib import Path


ROOT = Path(__file__).resolve().parents[2]


def docker(*args):
    return subprocess.check_output(["docker", *args], cwd=ROOT, text=True).strip()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--agent", default="dd-agent")
    parser.add_argument("--project-name", help="Same Compose project name used to start Supay")
    parser.add_argument("--env-file", help="Same Compose environment file used to start Supay")
    args = parser.parse_args()
    compose = ["compose", "-f", "docker-compose.yml", "-f", "docker-compose.datadog.yml",
               "--profile", "selfhosted"]
    if args.project_name:
        compose += ["--project-name", args.project_name]
    if args.env_file:
        compose += ["--env-file", args.env_file]

    # Capture config privately: it contains credentials. Never print it.
    config = json.loads(docker(*compose, "config", "--format", "json"))
    agent = json.loads(docker("inspect", args.agent))[0]
    if not agent["State"]["Running"]:
        raise RuntimeError("Start the existing Agent before running this script")
    postgres_id = docker(*compose, "ps", "-q", "postgres")
    if not postgres_id:
        raise RuntimeError("Start Supay's PostgreSQL service first")
    postgres = json.loads(docker("inspect", postgres_id))[0]
    init_id = docker(*compose, "ps", "-a", "-q", "postgres-monitor-init")
    if not init_id:
        raise RuntimeError("Run postgres-monitor-init before configuring the check")
    state = json.loads(docker("inspect", init_id))[0]["State"]
    if state["Status"] != "exited" or state["ExitCode"] != 0:
        raise RuntimeError("postgres-monitor-init must finish successfully first")

    network = config["networks"]["default"]["name"]
    if network not in postgres["NetworkSettings"]["Networks"]:
        raise RuntimeError("PostgreSQL is not connected to the expected Compose network")
    if network not in agent["NetworkSettings"]["Networks"]:
        docker("network", "connect", network, args.agent)
        print(f"Connected {args.agent} to {network}")

    env = config["services"]["postgres-monitor-init"]["environment"]
    labels = config["services"]["postgres"]["labels"]
    # JSON is valid YAML; encoding handles quotes and newlines in passwords safely.
    check = json.dumps({"init_config": {}, "instances": [{
        "host": postgres["Name"].lstrip("/"), "port": 5432,
        "username": "datadog", "password": env["DD_POSTGRES_PASSWORD"],
        "dbname": env["PGDATABASE"],
        "tags": [f"{tag}:{labels['com.datadoghq.tags.' + tag]}"
                 for tag in ("service", "env", "version")],
    }]}, indent=2) + "\n"
    # Separate filename preserves checks for other PostgreSQL instances on this Agent.
    target = "/etc/datadog-agent/conf.d/postgres.d/supay-" + postgres["Name"].lstrip("/") + ".yaml"
    with tempfile.TemporaryDirectory(prefix="supay-datadog-") as tmp:
        local = Path(tmp) / "supay.yaml"
        local.write_text(check)
        local.chmod(0o600)
        previous = Path(tmp) / "previous.yaml"
        copied = subprocess.run(["docker", "cp", f"{args.agent}:{target}", str(previous)],
                                stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        matches = copied.returncode == 0 and previous.read_text() == check
        if matches and docker("exec", "--user", "0", args.agent, "stat", "-c", "%U:%a", target) == "dd-agent:600":
            print("PostgreSQL check already configured; no restart needed")
            return
        docker("exec", "--user", "0", args.agent, "mkdir", "-p", str(Path(target).parent))
        docker("cp", str(local), f"{args.agent}:{target}")
        docker("exec", "--user", "0", args.agent, "chown", "dd-agent", target)
        docker("exec", "--user", "0", args.agent, "chmod", "600", target)
    # Reuse the current container, API key, mounts and log settings.
    docker("restart", args.agent)
    print(f"Installed Supay PostgreSQL check and restarted {args.agent}")
    print("Verify with: docker exec " + args.agent + " agent status")


if __name__ == "__main__":
    try:
        main()
    except (RuntimeError, subprocess.CalledProcessError, KeyError, ValueError) as error:
        # Avoid echoing captured configuration or credentials in exceptions.
        raise SystemExit("Agent setup failed: " + (str(error) if isinstance(error, RuntimeError)
                                                   else "check Docker, Compose and the required .env variables"))
