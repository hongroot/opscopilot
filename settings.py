"""Load local connector configuration without replacing process-level settings."""

import logging
from pathlib import Path
from dotenv import load_dotenv

load_dotenv(Path(__file__).with_name(".env"), override=False, interpolate=False)
# Webhook URLs can contain private tokens.
logging.getLogger("httpx").setLevel(logging.WARNING)
import vault

vault.boot()
