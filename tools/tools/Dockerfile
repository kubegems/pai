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

# NOTICE: IF THE BUILD STAGE IS SLOWLY, DON'T USE ALPINE BASE IMAGE.
# ALPINE IMAGE CAN'T USE WHEELS DIRECTLY, WILL REBUILD DEPENDENCIES.

FROM python:3.10-slim-buster
LABEL maintainer="support@kubegems.io"
COPY ./apt.source.list /etc/apt/source.list
RUN apt update && apt install -y g++ curl git

COPY src /root/workspace
WORKDIR /root/workspace
RUN pip install --upgrade cmake pip -i https://mirrors.cloud.tencent.com/pypi/simple
RUN pip install -r req.txt -i https://mirrors.cloud.tencent.com/pypi/simple
