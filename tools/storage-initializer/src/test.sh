#!/bin/bash

export PAI_MODE=dev
export PAI_JOB_TYPE="model-hg" PAI_HF_KIND=model PAI_HF_NAME="bert-base-chinese" PAI_HF_REV="" PAI_HF_TOKEN=""
# export PAI_JOB_TYPE="dataset-hg" PAI_HF_KIND=dataset PAI_HF_NAME="allenai/nllb" PAI_HF_REV="" PAI_HF_TOKEN=""

# export PAI_JOB_TYPE="model-url" PAI_DATA_URL=${PAI_DATA_URL} PAI_DATA_FMT=${PAI_DATA_FMT}
# export PAI_JOB_TYPE="dataset-url" PAI_DATA_URL=${PAI_DATA_URL} PAI_DATA_FMT=${PAI_DATA_FMT}
# export PAI_JOB_TYPE="coderepo" PAI_REPO_URL=${PAI_REPO_URL} PAI_REPO_REV=${PAI_REPO_REV} PAI_REPO_USER=${PAI_REPO_USER} PAI_REPO_PASS=${PAI_REPO_PASS}

./run.sh