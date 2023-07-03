#!/bin/bash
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


set -xe

echo "kubegems-pai storage-initializer"

# JOB_TYPE must provide
PAI_JOB_TYPE=${PAI_JOB_TYPE:-unknow}

# huggingface task params
PAI_HF_KIND=${PAI_HF_KIND}
PAI_HF_NAME=${PAI_HF_NAME}
PAI_HF_REV=${PAI_HF_REV}
PAI_HF_TOKEN=${PAI_HF_TOKEN}

# url task params
PAI_DATA_URL=${PAI_DATA_URL}
PAI_DATA_FMT=${PAI_DATA_FMT}

# code repo task params
PAI_REPO_URL=${PAI_REPO_URL}
PAI_REPO_REV=${PAI_REPO_REV}
PAI_REPO_USER=${PAI_REPO_USER}
PAI_REPO_PASS=${PAI_REPO_PASS}


if [ ${PAI_MODE}  == "dev" ];then
    DATA_DIR="./datas"
else
    DATA_DIR="/datas"
fi


download() {
    if [ -z $PAI_DATA_URL ];then
        echo "PAI_DATA_URL is empty, exist now!"
        exit 1
    fi
    if [ $PAI_DATA_FMT == "raw"];then
        curl -SL -O $PAI_DATA_URL
    else
        curl -L -S -o target $PAI_DATA_URL
        case $PAI_DATA_FMT in
        "zip")
            unzip target -d $DATA_DIR
            ;;
        "tgz")
            tar xvf target -C $DATA_DIR
            ;;
        "tar")
            tar xvf target -C $DATA_DIR
            ;;
        *)
            echo "unsupport data format ${PAI_DATA_FMT}"
            exit 1
            ;;
        esac
    fi
}

coderepo() {
    python gengitconfig.py
    git clone $PAI_REPO_URL $DATA_DIR
}


start() {
    case ${PAI_JOB_TYPE} in
    "model-hg")
        huggingface/download.py
        ;;
    "dataset-hg")
        huggingface/download.py
        ;;
    "model-url")
        download
        ;;
    "dataset-url")
        download
        ;;
    "coderepo")
        coderepo
        ;;
    *)
        echo "unsupport task type ${PAI_JOB_TYPE}"
        exit 1
        ;;
    esac
}


start
