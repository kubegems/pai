#!/usr/bin/python3

import os
from urllib.parse import urlparse


repo_url = os.environ.get("PAI_REPO_URL")
# repo_rev = os.environ.get("PAI_REPO_REV")
repo_user = os.environ.get("PAI_REPO_USER")
repo_pass = os.environ.get("PAI_REPO_PASS")

parsed = urlparse(repo_url)

scheme = parsed.scheme
hostname = parsed.hostname
credentials = os.path.expanduser("~/.git-credentials")


with open(credentials, "w", encoding="utf-8") as f:
    f.write(f"{scheme}://{repo_user}:{repo_pass}@{hostname}")
