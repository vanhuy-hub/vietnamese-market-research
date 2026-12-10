from __future__ import annotations

import os
from dataclasses import dataclass
from pathlib import Path

from .env import load_project_env


@dataclass(frozen=True)
class Settings:
    base_url: str = "https://pxweb.nso.gov.vn/api/v1"
    web_base_url: str = "https://pxweb.nso.gov.vn/pxweb"
    language: str = "vi"
    raw_dir: Path = Path("data/raw/pxweb")
    timeout_seconds: float = 60.0
    min_interval_seconds: float = 1.0
    max_retries: int = 4
    user_agent: str = "VietnamMarketResearchBot/0.1 contact=unset"
    max_cells: int = 50_000

    @classmethod
    def from_env(cls) -> "Settings":
        load_project_env()
        return cls(
            base_url=os.getenv("CRAWEB_BASE_URL", cls.base_url).rstrip("/"),
            web_base_url=os.getenv(
                "CRAWEB_WEB_BASE_URL", cls.web_base_url
            ).rstrip("/"),
            language=os.getenv("CRAWEB_LANGUAGE", cls.language),
            raw_dir=Path(os.getenv("CRAWEB_RAW_DIR", str(cls.raw_dir))),
            timeout_seconds=float(
                os.getenv("CRAWEB_TIMEOUT_SECONDS", str(cls.timeout_seconds))
            ),
            min_interval_seconds=float(
                os.getenv(
                    "CRAWEB_MIN_INTERVAL_SECONDS",
                    str(cls.min_interval_seconds),
                )
            ),
            max_retries=int(
                os.getenv("CRAWEB_MAX_RETRIES", str(cls.max_retries))
            ),
            user_agent=os.getenv("CRAWEB_USER_AGENT", cls.user_agent),
            max_cells=int(os.getenv("CRAWEB_MAX_CELLS", str(cls.max_cells))),
        )

