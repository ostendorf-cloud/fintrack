# SPDX-License-Identifier: Elastic-2.0
"""Installs the chart into a throwaway k3s cluster with the images built from the branch.

The cluster is k3s in one container. It is k3s and not kind on purpose: k3s enforces NetworkPolicy
with kube-router, the controller of production, and a new pod waits about two seconds before
kube-router lets it through a policy. The default network of kind (kindnet) enforces no policy at
all, so a start-up that fails in that gap passes on kind and fails in production.

The check loads the images that the task built, and starts a PostgreSQL and the sign-in stub from
`ci/backing-fixture.yaml` in a namespace of their own, behind a NetworkPolicy that admits the
namespace of the chart only. PostgreSQL creates the role of the server from
`build/postgres/roles.sql` at its first start. The check then creates the four Secrets and installs
the chart with the NetworkPolicies and the Ingresses on. The install runs with `--wait`,
`--wait-for-jobs` and `--rollback-on-failure` (the new name of `--atomic` in Helm 4).

The check proves both policies: a pod of the namespace of the chart reaches the API and the
database, a pod of `default` reaches neither. It runs `helm test`, loads the probes of the API and
the settings of the web app through the Services, starts a sign-in, which proves that the API
reaches its provider, and upgrades twice, with a changed log level and with the container hardening
switched off. `helm test` runs after each upgrade. A test that did not run, or did not pass, fails
the check. The cluster is deleted at the end, also after a failure. A failure prints the pods, the
events and the logs of the API and of the migration.

Usage:
    python scripts/chart_install.py "<compose command>"

The container engine is the first word of the Compose command.
"""

from __future__ import annotations

import os
import platform
import shlex
import socket
import subprocess
import sys
import tempfile
import time
from collections.abc import Callable, Sequence
from dataclasses import dataclass
from pathlib import Path

from release import CHART as PROJECT

ROOT = Path(__file__).resolve().parent.parent
CHART = ROOT / "charts" / PROJECT
NAMESPACE = PROJECT
# The database and the sign-in stub are dependencies and have a namespace of their own.
BACKING_NAMESPACE = f"{PROJECT}-backing"
RELEASE = PROJECT
# The Services of the chart.
API = f"{RELEASE}-api"
APP = f"{RELEASE}-app"
# The cluster image, by tag and digest. The tag is the Kubernetes version of `kubectl` in mise.toml.
K3S_IMAGE = (
    "rancher/k3s:v1.37.4-k3s1@sha256:"
    "df13d70f3ae9f8b4fc60516ef6c78d6f7da7367e41016611ed9a7f2e9b804f9a"
)
# Compose builds these images. The engines name them differently (Podman adds localhost/), so the
# check tags each as localhost/<name>:local and loads that name into the cluster.
BUILT_IMAGES = (f"{PROJECT}-api:local", f"{PROJECT}-app:local", f"{PROJECT}-oidc-stub:local")
IMAGE, APP_IMAGE, STUB_IMAGE = (f"localhost/{built}" for built in BUILT_IMAGES)
IMAGE_REPOSITORY = IMAGE.rsplit(":", 1)[0]
# The other images of the cluster, pinned: the database of compose.yaml and a client with curl.
POSTGRES_SOURCE = (
    "docker.io/library/postgres:18.7-alpine3.25@sha256:"
    "5a7b763f3942d5a6fb42d1d966db8b86de69dfb6ebe7a95670231bc110622a9d"
)
POSTGRES_IMAGE = f"localhost/{PROJECT}-ci-postgres:local"
CURL_SOURCE = (
    "docker.io/curlimages/curl:8.24.0@sha256:"
    "7e4453d5b75226300a567e6b7b865d8c0da503d1550bbf5cd57849d69c8d9d4c"
)
CURL_IMAGE = f"localhost/{PROJECT}-ci-curl:local"
# The database as the pods of the chart reach it.
DATABASE_HOST = f"postgres.{BACKING_NAMESPACE}"
DATABASE = f"{DATABASE_HOST}:5432/cashflut?sslmode=disable"
# The script that creates the role of the server, with the password of a throwaway setup.
ROLES_FILE = ROOT / "build" / "postgres" / "roles.sql"
# Made up values of the throwaway installation. The server connects as the role that row-level
# security binds, the migration as the owner.
SECRETS = {
    f"{PROJECT}-database": f"url=postgres://cashflut_app:cashflut_app@{DATABASE}",
    f"{PROJECT}-database-owner": f"url=postgres://cashflut:cashflut@{DATABASE}",
    f"{PROJECT}-oidc": "clientSecret=cashflut-local-secret",
    f"{PROJECT}-key": "key=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
}
# How long a pod of a policy proof tries, allowed and blocked alike.
PROBE_SECONDS = 20

# The public address of the API in this installation. The server answers requests for its host only.
PUBLIC_HOST = "localhost:8080"

Runner = Callable[[Sequence[str]], int]
Capture = Callable[[Sequence[str]], tuple[int, str]]
Writer = Callable[[str, str], None]


@dataclass(frozen=True)
class Step:
    """One command. With expect the output of the command must equal it, with contains it must
    hold it. With blocked the command must fail. With retries a failing command runs again after
    a pause. With write_to the output goes to that file, after the text of replace (old, new) is
    swapped."""

    label: str
    command: list[str]
    expect: str | None = None
    contains: str | None = None
    blocked: bool = False
    retries: int = 0
    write_to: str | None = None
    replace: tuple[str, str] | None = None


# The Service, the path below it and the text the answer must hold.
ADDRESSES = (
    (API, "/healthz", "ok"),
    (API, "/readyz", "ready"),
    (APP, "/config.json", "http://localhost:8080"),
)

# The contexts of the second upgrade. The values file of ci/ is not used: it holds example hosts and
# would replace the ones of the test.
HARDENING_OFF = (
    "--set", "api.hardeningEnabled=false",
    "--set", "app.hardeningEnabled=false",
    "--set-json", 'api.podSecurityContext={"runAsNonRoot":true,"runAsUser":65532,"fsGroup":65532}',
    "--set-json", 'api.securityContext={"readOnlyRootFilesystem":true}',
    "--set-json", 'app.podSecurityContext={"runAsNonRoot":true,"runAsUser":65532}',
    "--set-json", 'app.securityContext={"readOnlyRootFilesystem":true}',
)  # fmt: skip


def engine_of(compose: str) -> str:
    """Returns the container engine, the first word of the Compose command."""
    return shlex.split(compose)[0]


def save_command(engine: str, image: str, archive: str, machine: str) -> list[str]:
    """Saves one image to an archive. Docker saves only the platform of the cluster: an image
    pulled by digest has no content for the other platforms, and the import would fail."""
    command = [engine, "save", "--output", archive]
    if engine == "docker":
        arch = {"x86_64": "amd64", "amd64": "amd64", "arm64": "arm64", "aarch64": "arm64"}.get(
            machine.lower(), machine
        )
        command += ["--platform", f"linux/{arch}"]
    return [*command, image]


def cluster_name(pid: int) -> str:
    return f"{RELEASE}-chart-{pid}"


def free_port() -> int:
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return int(sock.getsockname()[1])


def install_arguments() -> list[str]:
    """The values that point the chart at the local images, and switch on what production has: the
    NetworkPolicies, which admit the pods of the own namespace only, and the Ingresses."""
    values = {
        "networkPolicyEnabled": "true",
        # The stub has no TLS, which the server accepts with a public address on loopback only.
        "publicUrl": f"http://{PUBLIC_HOST}",
        "appUrl": "http://localhost:3000",
        "api.imageRepository": IMAGE.rsplit(":", 1)[0],
        "api.imageTag": "local",
        "api.imagePullPolicy": "Never",
        "api.ingressEnabled": "true",
        "api.ingressHost": "api.example.test",
        "api.oidcIssuer": f"http://oidc-stub.{BACKING_NAMESPACE}:8090",
        "api.oidcClientId": "cashflut-local",
        "api.allowedEmails[0]": "user@example.com",
        "api.databaseUrlSecretName": f"{PROJECT}-database",
        "api.oidcClientSecretName": f"{PROJECT}-oidc",
        "api.encryptionKeySecretName": f"{PROJECT}-key",
        "app.imageRepository": APP_IMAGE.rsplit(":", 1)[0],
        "app.imageTag": "local",
        "app.imagePullPolicy": "Never",
        "app.ingressEnabled": "true",
        "app.ingressHost": "app.example.test",
        "migrate.databaseUrlSecretName": f"{PROJECT}-database-owner",
    }
    arguments: list[str] = []
    for key, value in values.items():
        arguments += ["--set", f"{key}={value}"]
    # A pod selector without a namespace selector means the namespace of the policy.
    return [*arguments, "--set-json", 'networkPolicyIngressFrom=[{"podSelector":{}}]']


def cluster_command(engine: str, name: str, port: int) -> list[str]:
    """Starts k3s. Traefik, the load balancer and the metrics server are off: the check needs none
    of them. The network policy controller, the storage class and the DNS stay on."""
    return [
        engine, "run", "--detach", "--name", name, "--privileged",
        "--tmpfs", "/run", "--tmpfs", "/var/run",
        "--publish", f"127.0.0.1:{port}:6443",
        K3S_IMAGE, "server",
        "--disable=traefik", "--disable=servicelb", "--disable=metrics-server",
        "--tls-san=127.0.0.1", "--write-kubeconfig-mode=644",
    ]  # fmt: skip


def probe_command(kubeconfig: str, name: str, namespace: str) -> list[str]:
    """A pod that runs the health check of the image against the Service and ends with its exit
    code. It runs in `namespace`, so the policy sees the namespace it comes from."""
    return [
        "kubectl", "--kubeconfig", kubeconfig, "run", name, "--namespace", namespace,
        "--rm", "--stdin", "--restart=Never", "--image", IMAGE, "--image-pull-policy=Never",
        "--env", f"CASHFLUT_LISTEN_ADDR={API}.{NAMESPACE}:8080",
        # A new pod waits a moment before the policy lets it through, so the check tries again.
        "--env", f"CASHFLUT_HEALTHCHECK_WAIT={PROBE_SECONDS}s", "--", "healthcheck",
    ]  # fmt: skip


def database_probe_command(kubeconfig: str, name: str, namespace: str) -> list[str]:
    """A pod that asks the database whether it takes connections, for up to PROBE_SECONDS."""
    script = (
        f"end=$(($(date +%s) + {PROBE_SECONDS})); "
        "while [ $(date +%s) -lt $end ]; do "
        f"pg_isready -h {DATABASE_HOST} -p 5432 -t 2 && exit 0; sleep 1; done; exit 1"
    )
    return [
        "kubectl", "--kubeconfig", kubeconfig, "run", name, "--namespace", namespace,
        "--rm", "--stdin", "--restart=Never", "--image", POSTGRES_IMAGE,
        "--image-pull-policy=Never", "--command", "--", "sh", "-c", script,
    ]  # fmt: skip


def image_steps(engine: str, name: str, archive_dir: str, image: str) -> list[Step]:
    """Loads one image of the host into the cluster."""
    file = image.split("/")[-1].split(":")[0] + ".tar"
    archive = str(Path(archive_dir) / file)
    return [
        Step(f"save {image}", save_command(engine, image, archive, platform.machine())),
        Step(f"copy {image}", [engine, "cp", archive, f"{name}:/tmp/{file}"]),
        Step(
            f"import {image}",
            [engine, "exec", name, "ctr", "--namespace", "k8s.io", "images", "import",
             f"/tmp/{file}"],
        ),
    ]  # fmt: skip


def setup_steps(engine: str, name: str, archive_dir: str, port: int) -> list[Step]:
    """The cluster, the images, the namespace, the Secrets, the database and the stub."""
    kubeconfig = str(Path(archive_dir) / "kubeconfig")
    kubectl = ["kubectl", "--kubeconfig", kubeconfig]
    namespaced = [*kubectl, "--namespace", NAMESPACE]
    backing = [*kubectl, "--namespace", BACKING_NAMESPACE]
    images: list[Step] = [
        *(
            Step(f"tag localhost/{built}", [engine, "tag", built, f"localhost/{built}"])
            for built in BUILT_IMAGES
        ),
        Step("pull the database", [engine, "pull", POSTGRES_SOURCE]),
        Step("tag the database", [engine, "tag", POSTGRES_SOURCE, POSTGRES_IMAGE]),
        Step("pull curl", [engine, "pull", CURL_SOURCE]),
        Step("tag curl", [engine, "tag", CURL_SOURCE, CURL_IMAGE]),
    ]
    for image in (IMAGE, APP_IMAGE, STUB_IMAGE, POSTGRES_IMAGE, CURL_IMAGE):
        images += image_steps(engine, name, archive_dir, image)
    secrets = [
        Step(
            f"create the Secret {secret}",
            [*namespaced, "create", "secret", "generic", secret, f"--from-literal={literal}"],
        )
        for secret, literal in SECRETS.items()
    ]
    return [
        Step("start the cluster", cluster_command(engine, name, port)),
        Step(
            "read the kubeconfig",
            [engine, "exec", name, "cat", "/etc/rancher/k3s/k3s.yaml"],
            retries=60,
            write_to=kubeconfig,
            replace=("https://127.0.0.1:6443", f"https://127.0.0.1:{port}"),
        ),
        Step(
            "wait for the node",
            [*kubectl, "wait", "--for=condition=Ready", "node", "--all", "--timeout=10s"],
            retries=30,
        ),
        *images,
        Step("create the namespace", [*kubectl, "create", "namespace", NAMESPACE]),
        Step(
            "create the namespace of the dependencies",
            [*kubectl, "create", "namespace", BACKING_NAMESPACE],
        ),
        *secrets,
        Step(
            "create the ConfigMap with the database roles",
            [*backing, "create", "configmap", "postgres-roles",
             f"--from-file=roles.sql={ROLES_FILE}"],
        ),
        Step(
            "start the database and the stub",
            [*backing, "apply", "--filename", str(CHART / "ci" / "backing-fixture.yaml")],
        ),
        Step(
            "wait for the database and the stub",
            [*backing, "wait", "--for=condition=Ready", "pod/postgres", "pod/oidc-stub",
             "--timeout=180s"],
        ),
    ]  # fmt: skip


def sign_in_step(kubeconfig: str) -> Step:
    """Starts a sign-in from a pod of the namespace. The API answers with the address of the
    stub only when it could read the configuration of the provider."""
    return Step(
        "start a sign-in",
        [
            "kubectl", "--kubeconfig", kubeconfig, "run", "sign-in", "--namespace", NAMESPACE,
            "--rm", "--stdin", "--restart=Never", "--image", CURL_IMAGE,
            "--image-pull-policy=Never", "--command", "--", "curl", "--silent", "--show-error",
            "--retry", "10", "--retry-all-errors", "--header", f"Host: {PUBLIC_HOST}",
            "--output", "/dev/null", "--write-out", "%{redirect_url}",
            f"http://{API}:8080/v1/auth/login",
        ],
        contains="http://oidc-stub.test/authorize",
    )  # fmt: skip


def address_steps(kubeconfig: str) -> list[Step]:
    """Loads the probes and the settings of the web app through the Services."""
    steps_: list[Step] = []
    for service, path, text in ADDRESSES:
        raw = f"/api/v1/namespaces/{NAMESPACE}/services/{service}:http/proxy{path}"
        steps_.append(
            Step(
                f"load {path}",
                ["kubectl", "--kubeconfig", kubeconfig, "get", "--raw", raw],
                contains=text,
                retries=15,
            )
        )
    return steps_


def policy_steps(kubeconfig: str) -> list[Step]:
    """A pod of the own namespace reaches the API and the database, a pod of another namespace
    reaches neither. A blocked step alone would pass with a broken image, so the allowed one before
    it is its control."""
    return [
        Step(
            "reach the API from a pod of its namespace",
            probe_command(kubeconfig, "policy-allowed", NAMESPACE),
            retries=10,
        ),
        Step(
            "see the policy block a pod of another namespace",
            probe_command(kubeconfig, "policy-blocked", "default"),
            blocked=True,
        ),
        Step(
            "reach the database from a pod of the namespace of the chart",
            database_probe_command(kubeconfig, "database-allowed", NAMESPACE),
            retries=2,
        ),
        Step(
            "see the policy of the database block a pod of another namespace",
            database_probe_command(kubeconfig, "database-blocked", "default"),
            blocked=True,
        ),
    ]


def helm_steps(kubeconfig: str) -> list[Step]:
    """Install, the policy proof, then two upgrades, each followed by the chart tests and a look
    at their pod."""
    kubectl = ["kubectl", "--kubeconfig", kubeconfig, "--namespace", NAMESPACE]
    base = ["--kubeconfig", kubeconfig, "--namespace", NAMESPACE]
    wait = ["--wait", "--wait-for-jobs", "--rollback-on-failure", "--timeout", "5m"]
    chart_test = ["helm", "test", RELEASE, *base, "--timeout", "3m", "--logs"]
    # The pod of the test hook stays after a pass, so a test that never ran is noticed.
    test_pod = [
        *kubectl,
        "get",
        "pods",
        "--selector",
        "app.kubernetes.io/component=test",
        "--output",
        "jsonpath={.items[*].status.phase}",
    ]
    upgrade = ["helm", "upgrade", RELEASE, str(CHART), *base, *wait, "--reuse-values"]
    return [
        Step(
            "install the chart",
            ["helm", "install", RELEASE, str(CHART), *base, *wait] + install_arguments(),
        ),
        *policy_steps(kubeconfig),
        Step("run the chart tests", chart_test),
        Step("see the chart test pod pass", test_pod, "Succeeded"),
        *address_steps(kubeconfig),
        sign_in_step(kubeconfig),
        Step("upgrade with a changed log level", [*upgrade, "--set", "api.logLevel=debug"]),
        Step("run the chart tests after the upgrade", chart_test),
        Step("see the chart test pod pass after the upgrade", test_pod, "Succeeded"),
        Step(
            "upgrade with the hardening switched off",
            [*upgrade, *HARDENING_OFF],
        ),
        Step("run the chart tests with the hardening off", chart_test),
        Step("see the chart test pod pass with the hardening off", test_pod, "Succeeded"),
    ]


def steps(engine: str, name: str, archive_dir: str, port: int) -> list[Step]:
    kubeconfig = str(Path(archive_dir) / "kubeconfig")
    return [*setup_steps(engine, name, archive_dir, port), *helm_steps(kubeconfig)]


def diagnose_commands(engine: str, name: str, archive_dir: str) -> list[list[str]]:
    """What a person needs after a failure: the pods, the events, the description of the pods and
    the logs of the API and of the migration. No command prints a Secret."""
    kubeconfig = str(Path(archive_dir) / "kubeconfig")
    kubectl = ["kubectl", "--kubeconfig", kubeconfig]
    mine = [*kubectl, "--namespace", NAMESPACE]
    return [
        [*kubectl, "get", "pods,networkpolicies", "--all-namespaces", "--output", "wide"],
        [*mine, "get", "events", "--sort-by", ".lastTimestamp"],
        [*mine, "logs", "--selector", "app.kubernetes.io/component=api", "--prefix",
         "--all-containers", "--ignore-errors", "--tail=50"],
        [*mine, "logs", "--selector", "app.kubernetes.io/component=migrate", "--prefix",
         "--all-containers", "--ignore-errors", "--tail=50"],
        [*mine, "describe", "pods"],
        ["helm", "history", RELEASE, "--kubeconfig", kubeconfig, "--namespace", NAMESPACE],
        [engine, "logs", "--tail", "40", name],
    ]  # fmt: skip


def run_step(
    step: Step,
    run: Runner,
    capture: Capture,
    write: Writer,
    pause: Callable[[float], None],
) -> bool:
    """Runs one step, again after a pause when it has retries. Returns whether it passed."""
    attempts = step.retries + 1
    ok = False
    for attempt in range(attempts):
        if attempt:
            pause(2)
        last = attempt == attempts - 1
        if step.write_to is not None:
            code, output = capture(step.command)
            ok = code == 0 and output != ""
            if ok:
                text = output
                if step.replace is not None:
                    text = text.replace(*step.replace)
                write(step.write_to, text)
        elif step.blocked:
            ok = run(step.command) != 0
            if ok is False and last:
                print(
                    "chart_install: the command succeeded, it should have failed", file=sys.stderr
                )
        elif step.contains is not None:
            code, output = capture(step.command)
            ok = code == 0 and step.contains in output
            if not ok and last:
                print(f"chart_install: {step.contains!r} is not in the answer", file=sys.stderr)
        elif step.expect is None:
            ok = run(step.command) == 0
        else:
            code, output = capture(step.command)
            ok = code == 0 and output.strip() == step.expect
            if not ok and last:
                print(
                    f"chart_install: expected {step.expect!r}, got {output.strip()!r}",
                    file=sys.stderr,
                )
        if ok:
            break
    return ok


def run_install(
    engine: str,
    name: str,
    archive_dir: str,
    port: int,
    run: Runner,
    capture: Capture,
    write: Writer,
    pause: Callable[[float], None] = time.sleep,
) -> int:
    """Runs the plan and always deletes the cluster. Returns the exit code."""
    try:
        for step in steps(engine, name, archive_dir, port):
            if not run_step(step, run, capture, write, pause):
                print(f"chart_install: failed to {step.label}", file=sys.stderr)
                for diagnose in diagnose_commands(engine, name, archive_dir):
                    print("== diagnosis:", " ".join(diagnose), flush=True)
                    run(diagnose)
                return 1
        print("chart_install: the chart installed, upgraded twice and its tests passed")
        return 0
    finally:
        run([engine, "rm", "--force", "--volumes", name])


def main(argv: list[str]) -> int:
    if len(argv) != 2:
        print("usage: chart_install.py <compose command>", file=sys.stderr)
        return 2
    engine = engine_of(argv[1])

    def run(command: Sequence[str]) -> int:
        print("+", " ".join(command), flush=True)
        return subprocess.run(list(command), check=False).returncode  # noqa: S603

    def capture(command: Sequence[str]) -> tuple[int, str]:
        result = subprocess.run(  # noqa: S603
            list(command), check=False, capture_output=True, text=True
        )
        return result.returncode, result.stdout

    def write(path: str, text: str) -> None:
        Path(path).write_text(text, encoding="utf-8")

    with tempfile.TemporaryDirectory() as archive_dir:
        return run_install(
            engine, cluster_name(os.getpid()), archive_dir, free_port(), run, capture, write
        )


if __name__ == "__main__":
    sys.exit(main(sys.argv))
