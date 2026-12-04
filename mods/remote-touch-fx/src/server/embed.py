#!/usr/bin/env python3
from pathlib import Path

source = Path(__file__).parents[1] / "web" / "app.html"
target = Path(__file__).with_name("web_assets.h")
data = source.read_bytes()
rows = [", ".join(f"0x{byte:02x}" for byte in data[i:i + 16]) for i in range(0, len(data), 16)]
target.write_text("static const unsigned char web_app[] = {\n  " + ",\n  ".join(rows) + "\n};\nstatic const unsigned int web_app_len = sizeof(web_app);\n")
