"""Start the managed preview with the cloud's system HTTP(S) proxy and CA settings."""
import os
from dotenv import dotenv_values
import uvicorn

def cloud_network():
    settings = dotenv_values("/etc/environment", interpolate=False)
    for key in ("HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "http_proxy",
                "https_proxy", "no_proxy", "SSL_CERT_FILE"):
        if settings.get(key):
            os.environ.setdefault(key, settings[key])

if __name__ == "__main__":
    cloud_network()
    uvicorn.run("app:app", host="0.0.0.0", port=int(os.getenv("PORT","3000")))
