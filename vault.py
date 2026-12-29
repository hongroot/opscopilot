"""Encrypted application secrets. Supply the master key separately from the data directory."""

from pathlib import Path
from cryptography.fernet import Fernet
import os, json, tempfile, getpass, re


def location():
    return Path(os.getenv("DATA_DIR", "data")) / "credentials.enc"


def cipher():
    return Fernet(os.environ["OPS_MASTER_KEY"].encode())


def load():
    path = location()
    if not path.exists():
        return {}
    return json.loads(cipher().decrypt(path.read_bytes()))


def save(name, value):
    data = load()
    if value is None:
        data.pop(name, None)
    else:
        data[name] = value
    path = location()
    path.parent.mkdir(parents=True, exist_ok=True)
    encrypted = cipher().encrypt(json.dumps(data).encode())
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as f:
        f.write(encrypted)
    os.replace(f.name, path)


def boot():
    for key, value in load().items():
        if key != "profile" and re.fullmatch("[A-Z][A-Z0-9_]+", key):
            os.environ.setdefault(key, value)


if __name__ == "__main__":
    import sys

    name = sys.argv[1]
    if not re.fullmatch("[A-Z][A-Z0-9_]+", name) or name == "OPS_MASTER_KEY":
        raise SystemExit("请指定服务端配置项")
    save(
        name, None if "--delete" in sys.argv else getpass.getpass("输入密钥或连接串：")
    )
