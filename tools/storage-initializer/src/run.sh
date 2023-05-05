#!/bin/bash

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
