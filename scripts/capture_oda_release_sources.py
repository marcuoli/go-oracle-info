#!/usr/bin/env python3
"""Capture the public ODA documentation index and patch evidence for catalog refresh."""

import argparse
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
from hashlib import sha256
from html.parser import HTMLParser
import json
from pathlib import Path
import re
from urllib.error import HTTPError, URLError
from urllib.parse import urljoin, urlsplit
from urllib.request import Request, urlopen

from direct_catalog_sources import evidence_time, verify_file

INDEX = "https://docs.oracle.com/en/engineered-systems/oracle-database-appliance/"
ODA_PATH = urlsplit(INDEX).path
RELEASE = r"\d+(?:\.\d+)+"
OLD_RELEASE_LINK = re.compile(rf"(?:Get Started with Oracle Database Appliance )?Release ({RELEASE})(?: \(X10\))?")
BOOK_PATH = re.compile(rf"{ODA_PATH}({RELEASE})/(?:[a-z][a-z0-9-]*/)?[a-z][a-z0-9-]*\.html")
MIN_RELEASES = 35


class Links(HTMLParser):
    def __init__(self, page):
        super().__init__(convert_charrefs=True)
        self.url = None
        self.text = []
        self.links = []
        self.feed(page.decode("utf-8", errors="replace"))

    def handle_starttag(self, name, attrs):
        if name == "a":
            self.url = dict(attrs).get("href")
            self.text = []

    def handle_data(self, data):
        if self.url:
            self.text.append(data)

    def handle_endtag(self, name):
        if name == "a" and self.url:
            self.links.append((self.url, " ".join("".join(self.text).split())))
            self.url = None


def is_oracle_docs(url):
    parsed = urlsplit(url)
    return parsed.scheme == "https" and parsed.hostname == "docs.oracle.com"


def release_indexes(index_url, page):
    """Read legacy release links and versioned documentation links on the bookshelf."""
    indexes = {}
    for href, title in Links(page).links:
        url = urljoin(index_url, href)
        if not is_oracle_docs(url):
            continue
        version = OLD_RELEASE_LINK.fullmatch(title)
        if version and (urlsplit(url).path.startswith(ODA_PATH) or urlsplit(url).path.startswith("/cd/")):
            indexes[version[1]] = url
            continue
        version = BOOK_PATH.fullmatch(urlsplit(url).path)
        if version:
            indexes.setdefault(version[1], urljoin(url, f"{ODA_PATH}{version[1]}/index.html"))
    return indexes


def retained_release_indexes(root):
    """Recover release links from the exact saved index of a complete prior capture."""
    receipt = json.loads((root / "sources.json").read_bytes())
    url, digest = receipt["index_url"], receipt["index_sha256"]
    if not is_oracle_docs(url) or urlsplit(url).path.rstrip("/") != ODA_PATH.rstrip("/"):
        raise ValueError("unexpected retained ODA index URL")
    checked_utc = receipt["checked_utc"]
    evidence_time(checked_utc, "retained ODA index capture")
    data = verify_file(root / "index.html", digest, "retained ODA index")
    indexes = release_indexes(url, data)
    if len(indexes) < MIN_RELEASES:
        raise ValueError("retained ODA index does not contain the complete historical release list")
    return indexes, (url, data, checked_utc)


def get(url):
    if not is_oracle_docs(url):
        raise ValueError(f"unexpected source host: {url}")
    with urlopen(Request(url, headers={"User-Agent": "go-oracle-info-catalog/1.0"}), timeout=20) as reply:
        if not is_oracle_docs(reply.url):
            raise ValueError(f"unexpected final source host: {reply.url}")
        return reply.url, reply.read()


def save(root, filename, url, raw):
    (root / filename).write_bytes(raw)
    return dict(url=url, file=filename, sha256=sha256(raw).hexdigest())


def archive(root, release, index_url):
    index_url, page = get(index_url)
    links = dict.fromkeys(
        urljoin(index_url, url) for url, label in Links(page).links
        if "release notes" in label.casefold()
        and is_oracle_docs(urljoin(index_url, url))
        and urlsplit(urljoin(index_url, url)).path.startswith("/cd/")
        and not urlsplit(url).path.endswith(".pdf")
    )
    saved = []
    for link in links:
        url, content = get(link)
        if release.rsplit(".", 1)[0].encode() in content or release.encode() in content:
            saved.append(save(root, f"{release}-archive-{len(saved) + 1}.html", url, content))
    if saved:
        return dict(status="archive_release_notes", archive=saved)
    return dict(status="archive_index_only")


def capture_release(root, release, index_url):
    record = dict(release=release, index_url=index_url)
    try:
        if "/oracle-database-appliance/" not in urlsplit(index_url).path:
            record.update(archive(root, release, index_url))
        else:
            target = urljoin(index_url, "cmtrn/oda-patches.html")
            url, page = get(target)
            if f"/oracle-database-appliance/{release}/" not in urlsplit(url).path or b"Patch Number" not in page:
                return dict(record, status="no_matching_patch_table", attempted_url=target)
            record.update(save(root, f"{release}.html", url, page), status="patch_table")
    except (HTTPError, URLError, TimeoutError, ValueError) as err:
        record.update(status="source_unavailable", error=str(err))
    return record


def main():
    args = argparse.ArgumentParser(description=__doc__)
    args.add_argument("--output-dir", type=Path, required=True)
    args.add_argument("--previous-capture", type=Path, help="prior complete ODA capture with its saved index and receipt")
    options = args.parse_args()
    root = options.output_dir
    index_url, data = get(INDEX)
    current = release_indexes(index_url, data)
    if not current:
        raise ValueError("ODA documentation index contains no recognized current releases")
    retained, historical = retained_release_indexes(options.previous_capture) if options.previous_capture else ({}, None)
    indexes = retained | current
    if len(indexes) < MIN_RELEASES:
        raise ValueError("ODA documentation index requires --previous-capture to retain historical release discovery")
    root.mkdir(parents=True, exist_ok=False)
    index = save(root, "index.html", index_url, data)
    with ThreadPoolExecutor(max_workers=4) as workers:
        releases = list(workers.map(lambda item: capture_release(root, *item), indexes.items()))
    receipt = dict(index_url=index["url"], index_sha256=index["sha256"],
                   checked_utc=datetime.now(timezone.utc).isoformat(), releases=releases)
    if historical and retained.keys() - current.keys():
        url, data, checked_utc = historical
        receipt["historical_index"] = dict(save(root, "historical-index.html", url, data), checked_utc=checked_utc)
        for record in releases:
            if record["release"] not in current:
                record["historical_index"] = True
    (root / "sources.json").write_text(json.dumps(receipt, indent=2) + "\n", encoding="utf-8")
    print(f"{len(releases)} releases, {sum(r['status'] == 'patch_table' for r in releases)} patch tables")
    for record in releases:
        if record["status"] != "patch_table":
            print(record["release"], record["status"])


if __name__ == "__main__":
    main()
