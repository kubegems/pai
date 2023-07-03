#!/usr/bin/python3
# Copyright (C) 2023 The Kubegems Authors
#
# This program is free software: you can redistribute it and/or modify
# it under the terms of the GNU Affero General Public License as published
# by the Free Software Foundation, either version 3 of the License, or
# (at your option) any later version.
#
# This program is distributed in the hope that it will be useful,
# but WITHOUT ANY WARRANTY; without even the implied warranty of
# MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
# GNU Affero General Public License for more details.
#
# You should have received a copy of the GNU Affero General Public License
# along with this program.  If not, see <https://www.gnu.org/licenses/>.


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
