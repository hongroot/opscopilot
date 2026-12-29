"""Bootstrap a local virtual environment and start the prebuilt workspace."""

from pathlib import Path
import os, sys, venv, subprocess

os.chdir(Path(__file__).resolve().parent)
env = Path(".venv")
exe = env / ("Scripts/python.exe" if os.name == "nt" else "bin/python")
if not exe.exists():
    venv.create(env, with_pip=True)
stamp = env / "studio-requirements.txt"
requirements = Path("requirements.txt").read_bytes()
if not stamp.exists() or stamp.read_bytes() != requirements:
    subprocess.check_call([str(exe), "-m", "pip", "install", "-r", "requirements.txt"])
    stamp.write_bytes(requirements)
os.execv(
    str(exe),
    [str(exe), "-m", "uvicorn", "app:app", "--host", "127.0.0.1", "--port", os.getenv("OPSCOPILOT_LOCAL_PORT", "8765")],
)
