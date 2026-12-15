#!/usr/bin/env python3
"""Generate a combined contributors avatar image for the DMP repositories."""

from __future__ import annotations

import io
import json
import os
import sys
import urllib.parse
import urllib.request
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from PIL import Image, ImageDraw

REPOSITORIES = [
    "miracleEverywhere/dst-management-platform-api",
    "miracleEverywhere/dst-management-platform-web",
    "miracleEverywhere/dst-management-platform-desktop",
    "miracleEverywhere/dst-management-platform-docs",
]

OUTPUT_PATH = Path(__file__).resolve().parents[2] / "docs" / "images" / "contributors.png"
AVATAR_SIZE = 80
COLUMNS = 6
GAP = 8
PADDING = 8
AVATAR_REQUEST_SIZE = 160  # 2x for sharper downscaling
API_URL = "https://api.github.com"


def request_json(url: str, token: str | None) -> list[dict]:
    headers = {
        "Accept": "application/vnd.github+json",
        "User-Agent": "dmp-contributors-workflow",
        "X-GitHub-Api-Version": "2022-11-28",
    }
    if token:
        headers["Authorization"] = f"Bearer {token}"
    req = urllib.request.Request(url, headers=headers)
    with urllib.request.urlopen(req, timeout=30) as response:
        data = json.load(response)
    if not isinstance(data, list):
        raise RuntimeError(f"Unexpected response from {url}: {type(data).__name__}")
    return data


def fetch_contributors(repo: str, token: str | None) -> list[dict]:
    contributors: list[dict] = []
    page = 1
    while True:
        url = f"{API_URL}/repos/{repo}/contributors?per_page=100&page={page}"
        batch = request_json(url, token)
        contributors.extend(batch)
        if len(batch) < 100:
            break
        page += 1
    return contributors


def download_avatar(url: str) -> Image.Image:
    parsed = urllib.parse.urlparse(url)
    query = dict(urllib.parse.parse_qsl(parsed.query))
    query["s"] = str(AVATAR_REQUEST_SIZE)
    url = urllib.parse.urlunparse(
        parsed._replace(query=urllib.parse.urlencode(query))
    )
    req = urllib.request.Request(url, headers={"User-Agent": "dmp-contributors-workflow"})
    with urllib.request.urlopen(req, timeout=30) as response:
        image_bytes = response.read()
    avatar = Image.open(io.BytesIO(image_bytes)).convert("RGBA")
    return avatar.resize((AVATAR_SIZE, AVATAR_SIZE), Image.Resampling.LANCZOS)


def make_circular(avatar: Image.Image) -> Image.Image:
    scale = 4
    mask = Image.new("L", (AVATAR_SIZE * scale, AVATAR_SIZE * scale), 0)
    draw = ImageDraw.Draw(mask)
    draw.ellipse(
        (0, 0, AVATAR_SIZE * scale - 1, AVATAR_SIZE * scale - 1),
        fill=255,
    )
    mask = mask.resize((AVATAR_SIZE, AVATAR_SIZE), Image.Resampling.LANCZOS)
    avatar = avatar.copy()
    avatar.putalpha(mask)
    return avatar


def main() -> int:
    token = os.environ.get("GITHUB_TOKEN") or os.environ.get("GH_TOKEN")
    if not token:
        print("GITHUB_TOKEN not set, using unauthenticated GitHub API", file=sys.stderr)

    seen_ids: set[int] = set()
    contributors: list[dict] = []
    for repo in REPOSITORIES:
        for contributor in fetch_contributors(repo, token):
            user_id = contributor.get("id")
            login = contributor.get("login")
            if user_id is None or not login:
                continue
            if user_id in seen_ids:
                continue
            seen_ids.add(user_id)
            contributors.append(contributor)

    if not contributors:
        print("No contributors found", file=sys.stderr)
        return 1

    with ThreadPoolExecutor(max_workers=8) as executor:
        avatars = list(
            executor.map(download_avatar, (c["avatar_url"] for c in contributors))
        )

    rows = (len(contributors) + COLUMNS - 1) // COLUMNS
    width = PADDING * 2 + COLUMNS * AVATAR_SIZE + (COLUMNS - 1) * GAP
    height = PADDING * 2 + rows * AVATAR_SIZE + (rows - 1) * GAP
    canvas = Image.new("RGBA", (width, height), (0, 0, 0, 0))

    for index, avatar in enumerate(avatars):
        row, col = divmod(index, COLUMNS)
        x = PADDING + col * (AVATAR_SIZE + GAP)
        y = PADDING + row * (AVATAR_SIZE + GAP)
        canvas.alpha_composite(make_circular(avatar), (x, y))

    OUTPUT_PATH.parent.mkdir(parents=True, exist_ok=True)
    canvas.save(OUTPUT_PATH, format="PNG", optimize=True)
    print(
        f"Generated {OUTPUT_PATH} with {len(contributors)} contributors "
        f"({width}x{height})"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
