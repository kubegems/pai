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


export PAI_MODE=dev
export PAI_JOB_TYPE="model-hg" PAI_HF_KIND=model PAI_HF_NAME="bert-base-chinese" PAI_HF_REV="" PAI_HF_TOKEN=""
# export PAI_JOB_TYPE="dataset-hg" PAI_HF_KIND=dataset PAI_HF_NAME="allenai/nllb" PAI_HF_REV="" PAI_HF_TOKEN=""

# export PAI_JOB_TYPE="model-url" PAI_DATA_URL=${PAI_DATA_URL} PAI_DATA_FMT=${PAI_DATA_FMT}
# export PAI_JOB_TYPE="dataset-url" PAI_DATA_URL=${PAI_DATA_URL} PAI_DATA_FMT=${PAI_DATA_FMT}
# export PAI_JOB_TYPE="coderepo" PAI_REPO_URL=${PAI_REPO_URL} PAI_REPO_REV=${PAI_REPO_REV} PAI_REPO_USER=${PAI_REPO_USER} PAI_REPO_PASS=${PAI_REPO_PASS}

./run.sh