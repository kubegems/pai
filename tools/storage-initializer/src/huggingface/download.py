#!/usr/bin/env python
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


"""donwload datasets or models from huggingface
"""
import os
import sys
from datasets import load_dataset
from huggingface_hub import snapshot_download


HF_KIND = "PAI_HF_KIND"
HF_NAME = "PAI_HF_NAME"
HF_REV = "PAI_HF_REV"
HF_TOKEN = "PAI_HF_TOKEN"
DEV = "PAI_MODE"


class Downloader:
    def __init__(self):
        self.mode = os.environ.get(DEV)
        self.name = os.environ.get(HF_NAME)
        self.kind = os.environ.get(HF_KIND)
        self.rev = os.environ.get(HF_REV)
        self.token = os.environ.get(HF_TOKEN)

    def run(self):
        if self.kind == "model":
            self.download_models()
        elif self.kind == "dataset":
            self.download_datasets()
        else:
            print(f"unknow task type {self.kind}")
            sys.exit(128)

    def download_datasets(self):
        kwargs = {"cache_dir": "./datas" if self.mode == "dev" else "/datas"}
        args = [self.name]
        if self.rev:
            kwargs["revision"] = self.rev
        load_dataset(*args, **kwargs)

    def download_models(self):
        kwargs = {"cache_dir": "./datas" if self.mode == "dev" else "/datas"}
        if self.name:
            kwargs["repo_id"] = self.name
        if self.rev:
            kwargs["revision"] = self.rev
        snapshot_download(**kwargs)


Downloader().run()
