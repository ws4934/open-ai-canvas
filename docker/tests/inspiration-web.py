import hashlib
import io
import json
from pathlib import Path
import subprocess
import sys
import time
import uuid
import zipfile


BASE = "http://127.0.0.1:8080"
CURRENT = "/data/system/inspiration-content/.canvas-inspirations/current"
BOOTSTRAP = Path(__file__).resolve().parents[2] / "web/bootstrap/inspiration-content-v1.zip"

# The unified image ships Node for the Agent. Use its loopback interface to keep
# the application offline throughout the test, without opening a host port.
FETCH = r"""
const [url, method, etag] = process.argv.slice(1);
const response = await fetch(url, {
    method,
    headers: etag ? {"If-None-Match": etag} : {},
    redirect: "manual",
    signal: AbortSignal.timeout(15000),
});
console.log(JSON.stringify([response.status, Object.fromEntries(response.headers)]));
process.stdout.write(Buffer.from(await response.arrayBuffer()));
"""


def docker(*args, data=None):
    return subprocess.run(["docker", *args], input=data, stdout=subprocess.PIPE, check=True).stdout


def wait_for_web(container):
    for _ in range(120):
        result = subprocess.run(
            ["docker", "exec", container, "wget", "-qO-", BASE + "/api/health/ready"],
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        if result.returncode == 0:
            return
        time.sleep(1)
    raise RuntimeError("Application did not become ready within 120 attempts")


def run(image):
    volume = docker("volume", "create", f"canvas-inspiration-test-{uuid.uuid4().hex}").decode().strip()
    container = ""
    try:
        container = docker(
            "run", "--detach", "--init", "--pull=never", "--network=none",
            "--volume", f"{volume}:/data", image,
        ).decode().strip()
        wait_for_web(container)

        def http(path, *, method="GET", status=200, etag=""):
            response = docker("exec", container, "node", "--input-type=module", "-e", FETCH, BASE + path, method, etag)
            metadata, body = response.split(b"\n", 1)
            code, headers = json.loads(metadata)
            assert code == status, f"{method} {path}: expected {status}, got {code}"
            return headers, body

        def content_version():
            return docker(
                "exec", container, "sh", "-ec",
                'if [ -e "$1" ] || [ -L "$1" ]; then readlink "$1"; fi', "sh", CURRENT,
            ).decode().strip()

        assert content_version() == ""
        for path in ("/", "/inspirations", "/inspirations/"):
            headers, page = http(path)
            assert headers["content-type"].startswith("text/html") and b'id="root"' in page
            assert f'<link rel="canonical" href="{BASE}{path}"'.encode() in page
        headers, body = http("/inspirations/manifest.json")
        assert headers["content-type"].startswith("application/json")
        manifest = json.loads(body)
        for source in ("haohaoxue", "seedance", "youmind"):
            catalog = json.loads(http(f"/inspirations/{source}.json")[1])
            assert catalog["count"] == len(catalog["entries"]) == manifest["sources"][source]["count"]
            path = next(entry["image"] for entry in catalog["entries"] if entry["image"].startswith("/"))
            assert http(path)[1][8:12] == b"WEBP"
            assert http(path, method="HEAD")[0]["content-type"].startswith("image/webp")
        http("/inspirations/gallery-pool.json", status=404)
        http("/inspiration-thumbs/seedance/missing.webp", status=404)
        http("/.canvas-inspirations/current/inspirations/manifest.json", status=404)

        credits = "/inspirations/credits.txt"
        headers, previous_credits = http(credits)
        embedded_etag = headers["etag"]
        http(credits, status=304, etag=embedded_etag)
        new_credits = b"v" * len(previous_credits)
        assert new_credits != previous_credits
        output = io.BytesIO()
        with zipfile.ZipFile(BOOTSTRAP) as source, zipfile.ZipFile(output, "w") as target:
            for member in source.infolist():
                target.writestr(member, new_credits if member.filename == credits[1:] else source.read(member))
        update = output.getvalue()
        digest = hashlib.sha256(update).hexdigest()
        install = ("exec", "-i", container, "canvas-inspiration-update", "install", digest)
        docker(*install, data=update)
        assert content_version() == "releases/" + digest
        headers, body = http(credits, etag=embedded_etag)
        assert body == new_credits and headers["etag"] != embedded_etag
        update_etag = headers["etag"]
        http(credits, status=304, etag=update_etag)
        failed = subprocess.run(["docker", *install], input=b"incomplete", capture_output=True)
        assert failed.returncode != 0 and content_version() == "releases/" + digest
        docker("restart", container)
        wait_for_web(container)
        assert http(credits)[1] == new_credits
        docker("exec", container, "canvas-inspiration-update", "rollback")
        assert content_version() == ""
        headers, body = http(credits, etag=update_etag)
        assert headers["etag"] == embedded_etag and body == previous_credits
        print("PASS offline first install, SPA and files, independent content update, conditional cache, restart and rollback")
    finally:
        if container:
            docker("rm", "--force", container)
        docker("volume", "rm", volume)


if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit("Usage: python3 docker/tests/inspiration-web.py <locally-built-application-image>")
    run(sys.argv[1])
