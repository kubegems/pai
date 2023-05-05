#!/usr/bin/env python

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
