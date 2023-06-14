"""
huggingface model and datasets index sync tool
"""

import logging
import os
import argparse
import json
from urllib.parse import urlencode
from dateutil.parser import parse
from huggingface_hub import (
    list_repo_files,
    hf_hub_download,
    list_repo_commits,
    model_info,
    dataset_info,
)
import requests


loger = logging.getLogger(__name__)


QUERY_TPL = {"p": 0, "sort": "downloads"}
HUGGINGFACE_MODEL_URL = "https://huggingface.co/models-json"
HUGGINGFACE_DATASET_URL = "https://huggingface.co/datasets-json"
gems_host = os.environ.get("GEMS_HOST")
gems_token = os.environ.get("GEMS_TOKEN")
gems_store_url = "http://{gems_host}/v1/sources/huggingface/{kind}"


class Store:
    def upsert(self, data, kind):
        raise NotImplementedError


class FileStore(Store):
    def __init__(self):
        self.file_ = open("./huggingface.index.json", "w")

    def __del__(self):
        if self.file_:
            self.file_.close()

    def upsert(self, data, kind):
        self.file_.write(json.dumps(data) + "\n")
        loger.info("%s %s upserted", kind, data["name"])


class GemsStore(Store):
    def upsert(self, data, kind):
        headers = {"Authorization": f"Bearer {gems_token}"}
        requests.put(
            gems_store_url.format(
                gems_host=gems_host,
                kind=kind,
            ),
            json=data,
            headers=headers,
        ).json()
        loger.info("%s %s upserted", kind, data["name"])


class Recorder:
    def record_page(self, page: int):
        raise NotImplementedError

    def get_page(self) -> int:
        raise NotImplementedError


class FileRecorder(Recorder):
    def record_page(self, page: int):
        loger.info("page %d finised", page)
        with open("./step", "w") as f:
            f.write(str(page))

    def get_page(self) -> int:
        page = 0
        if os.path.exists("step"):
            with open("./step", "r") as f:
                content = f.read()
            try:
                page = int(content)
            except Exception:
                page = 0
        loger.info("previous page is %d", page)
        return page


class Crawler:
    def __init__(self, kind: str, name: str, store: Store, recorder: Recorder):
        self.kind = kind
        self.name = name
        self.store = store
        self.recorder = recorder

    def crawl_one(self, target_id, kind):
        try:
            if kind == "model":
                dinfo = model_info(target_id)
            else:
                dinfo = dataset_info(target_id)
        except Exception:
            return
        info = {
            "source": "huggingface",
            "name": target_id,
            "kind": kind,
            "tags": dinfo.tags,
            "enabled": True,
            "author": dinfo.author,
            "task": getattr(dinfo, "pipeline_tag", ""),
            "license": (getattr(dinfo, "cardData", None) or {}).get("license", ""),
            "framework": getattr(dinfo, "library_name", ""),
            "paper": {},
            "donwloads": getattr(dinfo, "downloads", 0),
            "likes": getattr(dinfo, "likes", 0),
            "versions": [],
            "lastModified": parse(dinfo.lastModified).isoformat("T"),
        }

        intro = ""
        try:
            local_file = hf_hub_download(
                target_id, repo_type=kind, filename="README.md"
            )
        except Exception:
            loger.info("get %s readme failed %s", kind, target_id)
            local_file = None
        if local_file:
            with open(local_file, "r") as f:
                intro = f.read()

        commits = list_repo_commits(repo_id=target_id, repo_type=kind)
        # 只保留最近十个版本
        commits = commits[:10]

        versions = []
        for commit in commits:
            files = list_repo_files(
                repo_id=target_id, repo_type=kind, revision=commit.commit_id
            )
            versions.append(
                {
                    "name": commit.commit_id[:8],
                    "intro": intro,
                    "creationTime": commit.created_at.isoformat("T"),
                    "files": [{"filename": file} for file in files],
                }
            )
        info["versions"] = versions
        if "versions" not in info:
            return
        self.store.upsert(info, kind)

    def _handle_page_data(self, datas):
        key = "models" if self.kind == "model" else "datasets"
        for el in datas[key]:
            self.crawl_one(el["id"], kind=self.kind)

    def crawl_all(self):
        if self.kind == "model":
            base_url = HUGGINGFACE_MODEL_URL
        else:
            base_url = HUGGINGFACE_DATASET_URL
        data = requests.get(f"{base_url}?{urlencode(QUERY_TPL)}").json()
        total = data["numTotalItems"]
        psize = data["numItemsPerPage"]

        pages = total // psize

        prev_page = self.recorder.get_page()
        for page_idx in range(prev_page, pages):
            # huggingface 的 page 是从0开始的
            QUERY_TPL["p"] = page_idx
            data = requests.get(f"{base_url}?{urlencode(QUERY_TPL)}").json()
            self._handle_page_data(data)
            self.recorder.record_page(page_idx)

    def run(self):
        if self.name == "all":
            self.crawl_all()
        else:
            self.crawl_one(self.name, kind=self.kind)


def parse_args():
    parser = argparse.ArgumentParser()
    subparser = parser.add_subparsers(dest="cmd", required=True)

    model_cmd = subparser.add_parser("model")
    model_cmd.add_argument("name", type=str, help="模型名字, all 表示全部")

    dataset_cmd = subparser.add_parser("dataset")
    dataset_cmd.add_argument("name", type=str, help="数据集名字, all 表示全部")

    parser.add_argument(
        "--store",
        type=str,
        default="file",
        choices=["file", "gems"],
        help="存储方式, 默认为文件方式, gems存储到gems api",
    )
    parser.add_argument(
        "--recorder", type=str, default="file", choices=["file"], help="进度记录方式, 默认为文件方式"
    )
    return parser.parse_args()


if __name__ == "__main__":
    args = parse_args()
    crawler = Crawler(args.cmd, args.name, FileStore(), FileRecorder())
    crawler.run()
