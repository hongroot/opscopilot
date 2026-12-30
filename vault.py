"""Encrypted application secrets. Supply the master key separately from the data directory."""

from pathlib import Path
from cryptography.fernet import Fernet
import os, json, tempfile, getpass, re


def location():
    return Path(os.getenv("DATA_DIR", "data")) / "credentials.enc"


def master_key_path():
    return Path(os.getenv("DATA_DIR", "data")) / ".master.key"


def ensure_local_key():
    """返回主密钥。优先 OPS_MASTER_KEY 环境变量；否则在 DATA_DIR 生成/读取
    仅本机可读(0600)的 .master.key，使页面保存的模型密钥重启后仍可解密。"""
    existing = os.environ.get("OPS_MASTER_KEY", "").strip()
    if existing:
        return existing
    kf = master_key_path()
    if kf.exists():
        key = kf.read_text(encoding="utf-8").strip()
        if key:
            os.environ["OPS_MASTER_KEY"] = key
            return key
    key = Fernet.generate_key().decode()
    kf.parent.mkdir(parents=True, exist_ok=True)
    kf.write_text(key, encoding="utf-8")
    try:
        os.chmod(kf, 0o600)
    except OSError:
        pass
    os.environ["OPS_MASTER_KEY"] = key
    return key


def cipher():
    return Fernet(ensure_local_key().encode())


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
